package floe

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"runtime/debug"
	"sort"
)

var (
	contextType = reflect.TypeFor[context.Context]()
	errorType   = reflect.TypeFor[error]()
)

type method struct {
	fn      reflect.Value // bound method value
	decl    reflect.Method
	service string
	wantCtx bool
	in      []reflect.Type
	out     reflect.Type // nil when the method returns no value
	hasErr  bool
}

// Bind exposes the exported methods of each service to the UI as "TypeName.Method".
//
// A method may take a context.Context first, then any JSON-decodable parameters, and may return nothing, a value, an error, or a value and an error.
// Anything else is a programming mistake and is reported here, at start-up, not on the first call.
func (a *App) Bind(services ...any) {
	for _, s := range services {
		if err := a.bind(s); err != nil {
			panic(err)
		}
	}
}

func (a *App) bind(service any) error {
	v := reflect.ValueOf(service)
	if !v.IsValid() || v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("floe: Bind wants a pointer to a struct, got %T", service)
	}
	t := v.Type()
	name := t.Elem().Name()
	if name == "" {
		return fmt.Errorf("floe: Bind wants a named type, got %T", service)
	}
	for i := 0; i < t.NumMethod(); i++ {
		decl := t.Method(i)
		m := &method{fn: v.Method(i), decl: decl, service: name}
		ft := m.fn.Type()
		if ft.IsVariadic() {
			return fmt.Errorf("floe: %s.%s is variadic; take a slice instead", name, decl.Name)
		}
		for p := 0; p < ft.NumIn(); p++ {
			in := ft.In(p)
			if p == 0 && in == contextType {
				m.wantCtx = true
				continue
			}
			if !decodable(in) {
				return fmt.Errorf("floe: %s.%s: parameter type %s cannot come from the UI", name, decl.Name, in)
			}
			m.in = append(m.in, in)
		}
		switch n := ft.NumOut(); {
		case n == 0:
		case n == 1 && ft.Out(0) == errorType:
			m.hasErr = true
		case n == 1:
			m.out = ft.Out(0)
		case n == 2 && ft.Out(1) == errorType:
			m.out, m.hasErr = ft.Out(0), true
		default:
			return fmt.Errorf("floe: %s.%s must return (), (T), (error) or (T, error)", name, decl.Name)
		}
		if m.out != nil && !decodable(m.out) {
			return fmt.Errorf("floe: %s.%s: result type %s cannot be sent to the UI", name, decl.Name, m.out)
		}
		key := name + "." + decl.Name
		if _, dup := a.methods[key]; dup {
			return fmt.Errorf("floe: %s is bound twice", key)
		}
		a.methods[key] = m
	}
	return nil
}

func decodable(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Chan, reflect.Func, reflect.UnsafePointer, reflect.Complex64, reflect.Complex128:
		return false
	case reflect.Interface:
		return t.NumMethod() == 0
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return decodable(t.Elem())
	case reflect.Map:
		return decodable(t.Elem())
	}
	return true
}

func (a *App) methodNames() []string {
	names := make([]string, 0, len(a.methods))
	for n := range a.methods {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// invoke runs one bound method with JSON arguments and returns its JSON result.
func (a *App) invoke(ctx context.Context, name string, body []byte) (result []byte, err error) {
	m, ok := a.methods[name]
	if name == closeMethod {
		return a.closeRequested(ctx, body)
	}
	if !ok {
		return nil, &Error{Code: "not_found", Message: "no such method: " + name}
	}
	var args []json.RawMessage
	if len(body) > 0 {
		if err := json.Unmarshal(body, &args); err != nil {
			return nil, &Error{Code: "bad_request", Message: "arguments are not a JSON array"}
		}
	}
	if len(args) != len(m.in) {
		return nil, &Error{Code: "bad_request", Message: fmt.Sprintf("%s takes %d arguments, got %d", name, len(m.in), len(args))}
	}
	in := make([]reflect.Value, 0, len(args)+1)
	if m.wantCtx {
		in = append(in, reflect.ValueOf(ctx))
	}
	for i, raw := range args {
		p := reflect.New(m.in[i])
		if err := json.Unmarshal(raw, p.Interface()); err != nil {
			return nil, &Error{Code: "bad_request", Message: fmt.Sprintf("%s: argument %d: %v", name, i+1, err)}
		}
		in = append(in, p.Elem())
	}
	defer func() {
		if r := recover(); r != nil {
			a.log.Error("method panicked", "method", name, "panic", r, "stack", string(debug.Stack()))
			result, err = nil, &Error{Code: "panic", Message: fmt.Sprintf("%s failed unexpectedly: %v", name, r)}
		}
	}()
	out := m.fn.Call(in)
	if m.hasErr {
		if e, _ := out[len(out)-1].Interface().(error); e != nil {
			return nil, e
		}
	}
	if m.out == nil {
		return []byte("null"), nil
	}
	return json.Marshal(out[0].Interface())
}
