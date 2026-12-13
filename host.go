package floe

import (
	"context"
	"encoding/json"
	"errors"
	"runtime/debug"
	"sync"

	"floe/internal/protocol"
)

// closeMethod is how the UI asks whether a window may close.
const closeMethod = "floe.closeRequested"

// ErrNoUI means a window or dialog was asked for while no UI could answer: before the application is ready, or as it ends.
var ErrNoUI = errors.New("floe: the user interface is not connected")

type hostAnswer struct {
	body []byte
	err  error
}

// On listens for an event sent by the UI. Handlers run one at a time, in the order the events arrived.
//
// The UI runtime itself sends "floe.window.closed" and "floe.window.focused" (on a change of focus, not at start-up).
func (a *App) On(name string, fn func(payload json.RawMessage)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.listeners == nil {
		a.listeners = map[string][]func(json.RawMessage){}
	}
	a.listeners[name] = append(a.listeners[name], fn)
}

// OnCloseRequested decides whether a window may close: return false to keep it open, for instance to protect unsaved work.
// It may show a dialog.
func (a *App) OnCloseRequested(fn func(ctx context.Context, window string) bool) { a.closeHandler = fn }

func (a *App) closeRequested(ctx context.Context, body []byte) ([]byte, error) {
	var args []string
	if err := json.Unmarshal(body, &args); err != nil || len(args) != 1 {
		return nil, &Error{Code: "bad_request", Message: "close request without a window"}
	}
	allow := a.closeHandler == nil || a.closeHandler(ctx, args[0])
	return json.Marshal(allow)
}

func (a *App) dispatch(name string, body []byte) {
	a.mu.Lock()
	list := append([]func(json.RawMessage){}, a.listeners[name]...)
	a.mu.Unlock()
	for _, fn := range list {
		func() {
			defer func() {
				if r := recover(); r != nil {
					a.log.Error("event handler panicked", "event", name, "panic", r, "stack", string(debug.Stack()))
				}
			}()
			fn(body)
		}()
	}
}

// Host asks the UI to do something and waits for the answer. Window and Dialog methods use it; call it directly to reach
// a handler the UI registered with backend.Handle. result may be nil.
func (a *App) Host(ctx context.Context, method string, args, result any) error {
	body, err := json.Marshal(args)
	if err != nil {
		return err
	}
	a.mu.Lock()
	w := a.writer
	if w == nil || a.hostCalls == nil {
		a.mu.Unlock()
		return ErrNoUI
	}
	a.hostID++
	id := a.hostID
	answer := make(chan hostAnswer, 1)
	a.hostCalls[id] = answer
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.hostCalls, id)
		a.mu.Unlock()
	}()

	if err := w.Write(protocol.Header{Type: protocol.Host, ID: id, Method: method}, body); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case r := <-answer:
		if r.err != nil || result == nil {
			return r.err
		}
		return json.Unmarshal(r.body, result)
	}
}

func (a *App) answerHost(h protocol.Header, body []byte) {
	a.mu.Lock()
	answer := a.hostCalls[h.ID]
	delete(a.hostCalls, h.ID)
	a.mu.Unlock()
	if answer == nil {
		return // given up on
	}
	if h.Type == protocol.HostFail {
		answer <- hostAnswer{err: &Error{Code: h.Code, Message: h.Message}}
		return
	}
	answer <- hostAnswer{body: body}
}

func (a *App) failHostCalls() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, answer := range a.hostCalls {
		answer <- hostAnswer{err: ErrNoUI}
	}
	a.hostCalls = nil
}

// queue runs functions in order on one goroutine. It never blocks the sender: a handler may be waiting for a frame
// that only the sender can deliver.
type queue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	items  []func()
	closed bool
}

func newQueue() *queue {
	q := &queue{}
	q.cond = sync.NewCond(&q.mu)
	go func() {
		for {
			q.mu.Lock()
			for len(q.items) == 0 && !q.closed {
				q.cond.Wait()
			}
			if len(q.items) == 0 {
				q.mu.Unlock()
				return
			}
			next := q.items[0]
			q.items = q.items[1:]
			q.mu.Unlock()
			next()
		}
	}()
	return q
}

func (q *queue) add(fn func()) {
	q.mu.Lock()
	q.items = append(q.items, fn)
	q.mu.Unlock()
	q.cond.Signal()
}

func (q *queue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.cond.Signal()
}
