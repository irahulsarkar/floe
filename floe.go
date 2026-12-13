// Package floe hosts a Go backend behind a native C# (WinUI 3 / Uno) user interface.
//
// The UI starts the backend as a child process and talks to it over its standard input and output. No port is opened, and the backend ends when the UI does.
//
//	func main() {
//		app := floe.New(floe.Options{Name: "Hello", Version: "1.0.0"})
//		app.Bind(&Greeter{})
//		if err := app.Run(); err != nil {
//			log.Fatal(err)
//		}
//	}
package floe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"floe/internal/codegen"
	"floe/internal/protocol"
)

const (
	// envTransport is set by the UI runtime when it starts the backend.
	envTransport = "FLOE_TRANSPORT"
	// envGenerate makes Run write the C# client to the named file and stop.
	envGenerate = "FLOE_GENERATE"
	// envNamespace is the C# namespace of the generated client.
	envNamespace = "FLOE_NAMESPACE"
)

// shutdownGrace is how long running calls get to finish once the UI has gone.
const shutdownGrace = 5 * time.Second

// Options describes the application.
type Options struct {
	Name    string
	Version string
	// Logger receives the framework's own messages. The default writes to standard error, which the UI runtime collects.
	Logger *slog.Logger
}

// Error is a failure with a code the UI can branch on. Any other error reaches the UI with code "error".
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// App is one backend.
type App struct {
	opts    Options
	log     *slog.Logger
	methods map[string]*method
	trace   bool // FLOE_TRACE: log every frame received
	handler http.Handler

	onStartup  func(context.Context) error
	onShutdown func()

	in  io.Reader
	out io.Writer

	closeHandler func(context.Context, string) bool

	views   sync.Mutex
	windows map[string]*mounted

	mu        sync.Mutex
	writer    *protocol.Writer // set once ready has been sent
	early     *protocol.Writer // for events emitted while starting up
	listeners map[string][]func(json.RawMessage)
	hostCalls map[uint64]chan hostAnswer
	hostID    uint64
	processes map[*Process]struct{}
}

// New creates an application. Call it first thing in main: from here on os.Stdout belongs to the protocol, and anything printed to it goes to standard error.
func New(opts Options) *App {
	a := &App{opts: opts, methods: map[string]*method{}, in: os.Stdin, trace: os.Getenv("FLOE_TRACE") != ""}
	if os.Getenv(envTransport) == "stdio" {
		a.out = os.Stdout
		os.Stdout = os.Stderr
	}
	a.log = opts.Logger
	if a.log == nil {
		a.log = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	return a
}

// OnStartup runs before the UI is told the backend is ready: open databases and apply migrations here. An error is shown to the UI and ends the program.
func (a *App) OnStartup(fn func(context.Context) error) { a.onStartup = fn }

// OnShutdown runs after the last call has finished.
func (a *App) OnShutdown(fn func()) { a.onShutdown = fn }

// HandleHTTP lets the UI call an existing HTTP API in process, without a listener. It may be called from OnStartup.
func (a *App) HandleHTTP(h http.Handler) { a.handler = h }

// Emit sends an event to the UI. It is safe from any goroutine, and does nothing before Run has connected.
func (a *App) Emit(name string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	a.mu.Lock()
	w := a.writer
	if w == nil {
		w = a.early
	}
	a.mu.Unlock()
	if w == nil {
		return nil
	}
	return w.Write(protocol.Header{Type: protocol.Event, Name: name}, body)
}

// Run serves the UI until it closes the connection.
func (a *App) Run() error {
	if path := os.Getenv(envGenerate); path != "" {
		return a.generate(path, os.Getenv(envNamespace))
	}
	if a.out == nil {
		return errors.New("floe: this is the backend of " + a.opts.Name + "; start it through its user interface (or `floe dev`)")
	}
	a.log.Info("backend started", "pid", os.Getpid())
	return a.serve(context.Background(), a.in, a.out)
}

func (a *App) generate(path, namespace string) error {
	methods := make([]codegen.Method, 0, len(a.methods))
	for _, name := range a.methodNames() {
		m := a.methods[name]
		methods = append(methods, codegen.Method{Service: m.service, Decl: m.decl, In: m.in, Out: m.out})
	}
	return codegen.WriteFile(path, namespace, methods)
}

func (a *App) serve(ctx context.Context, in io.Reader, out io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	w := protocol.NewWriter(out)
	a.mu.Lock()
	a.early = w
	a.mu.Unlock()
	// Children started by the application never outlive it.
	defer a.stopProcesses()

	if a.onStartup != nil {
		if err := a.onStartup(ctx); err != nil {
			_ = w.Write(protocol.Header{Type: protocol.Fatal, Message: err.Error()}, nil)
			return fmt.Errorf("floe: startup: %w", err)
		}
	}
	if a.onShutdown != nil {
		defer a.onShutdown()
	}
	if err := w.Write(protocol.Header{Type: protocol.Ready, Protocol: protocol.Version, Name: a.opts.Name, Version: a.opts.Version}, nil); err != nil {
		return err
	}
	// Only now can the UI answer: host requests made before this fail instead of hanging.
	a.mu.Lock()
	a.writer = w
	a.hostCalls = map[uint64]chan hostAnswer{}
	a.mu.Unlock()
	events := newQueue()
	defer events.close()

	var (
		wg      sync.WaitGroup
		pending = map[uint64]context.CancelFunc{}
		pmu     sync.Mutex
		readErr error
	)
	start := func(id uint64, run func(context.Context)) {
		callCtx, stop := context.WithCancel(ctx)
		pmu.Lock()
		pending[id] = stop
		pmu.Unlock()
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				pmu.Lock()
				delete(pending, id)
				pmu.Unlock()
				stop()
			}()
			run(callCtx)
		}()
	}

loop:
	for {
		h, body, err := protocol.Read(in)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				readErr = err
			}
			break
		}
		if a.trace {
			a.log.Info("frame", "type", h.Type, "id", h.ID, "method", h.Method, "name", h.Name, "bytes", len(body))
		}
		switch h.Type {
		case protocol.Reply, protocol.HostFail:
			a.answerHost(h, body)
		case protocol.Event:
			events.add(func() { a.dispatch(h.Name, body) })
		case protocol.Call:
			start(h.ID, func(ctx context.Context) { a.answerCall(ctx, w, h, body) })
		case protocol.HTTP:
			start(h.ID, func(ctx context.Context) { a.answerHTTP(ctx, w, h, body) })
		case protocol.Cancel:
			pmu.Lock()
			if stop := pending[h.ID]; stop != nil {
				stop()
			}
			pmu.Unlock()
		case protocol.Shutdown:
			break loop
		default:
			a.log.Warn("unknown frame", "type", h.Type)
		}
	}

	// Nothing can answer a host request any more.
	a.failHostCalls()

	// Let what is running finish, then tell it to stop.
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(shutdownGrace):
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			a.log.Warn("calls still running at exit")
		}
	}
	return readErr
}

func (a *App) answerCall(ctx context.Context, w *protocol.Writer, h protocol.Header, body []byte) {
	result, err := a.invoke(ctx, h.Method, body)
	if err == nil {
		if werr := w.Write(protocol.Header{Type: protocol.Result, ID: h.ID}, result); werr != nil {
			err = werr
		}
	}
	if err != nil {
		a.fail(w, h.ID, err)
	}
}

func (a *App) fail(w *protocol.Writer, id uint64, err error) {
	code := "error"
	var fe *Error
	if errors.As(err, &fe) && fe.Code != "" {
		code = fe.Code
	} else if errors.Is(err, context.Canceled) {
		code = "cancelled"
	}
	if werr := w.Write(protocol.Header{Type: protocol.Error, ID: id, Code: code, Message: err.Error()}, nil); werr != nil {
		a.log.Error("could not answer the UI", "error", werr)
	}
}
