package floe

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"floe/internal/protocol"
)

// drive drives an app over pipes, as the native runtime would.
func drive(t *testing.T, a *App) (send func(protocol.Header, string), next func() (protocol.Header, string)) {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- a.serve(context.Background(), inR, outW) }()
	w := protocol.NewWriter(inW)
	send = func(h protocol.Header, body string) {
		if err := w.Write(h, []byte(body)); err != nil {
			t.Error(err)
		}
	}
	next = func() (protocol.Header, string) {
		h, body, err := protocol.Read(outR)
		if err != nil {
			t.Fatal(err)
		}
		return h, string(body)
	}
	t.Cleanup(func() {
		inW.Close()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("serve did not end")
		}
	})
	if h, _ := next(); h.Type != protocol.Ready {
		t.Fatalf("first frame %q", h.Type)
	}
	return send, next
}

func TestHostCallAndReply(t *testing.T) {
	a := New(Options{Name: "t"})
	got := make(chan string, 1)
	a.On("ask", func(json.RawMessage) {
		button, err := a.ShowMessage(context.Background(), MessageDialog{Title: "Delete?", Buttons: []string{"Yes", "No"}})
		if err != nil {
			button = err.Error()
		}
		got <- button
	})
	send, next := drive(t, a)
	send(protocol.Header{Type: protocol.Event, Name: "ask"}, "null")
	h, body := next()
	if h.Type != protocol.Host || h.Method != "dialog.message" || !strings.Contains(body, "Delete?") {
		t.Fatalf("got %+v %s", h, body)
	}
	send(protocol.Header{Type: protocol.Reply, ID: h.ID}, `"Yes"`)
	if b := <-got; b != "Yes" {
		t.Fatalf("button %q", b)
	}
}

func TestCloseRequested(t *testing.T) {
	a := New(Options{Name: "t"})
	a.OnCloseRequested(func(_ context.Context, window string) bool { return window != MainWindow })
	send, next := drive(t, a)
	send(protocol.Header{Type: protocol.Call, ID: 1, Method: closeMethod}, `["main"]`)
	if h, body := next(); h.Type != protocol.Result || body != "false" {
		t.Fatalf("got %+v %s", h, body)
	}
}

func TestHostBeforeReady(t *testing.T) {
	if err := New(Options{}).Quit(context.Background()); err != ErrNoUI {
		t.Fatalf("got %v", err)
	}
}

func TestProcessOutputAndStop(t *testing.T) {
	if os.Getenv("FLOE_CHILD") == "1" {
		os.Stdout.WriteString("hello\n")
		time.Sleep(time.Minute)
		return
	}
	a := New(Options{})
	lines := make(chan string, 16)
	p, err := a.Start(Command{Path: os.Args[0], Args: []string{"-test.run=TestProcessOutputAndStop"}, Env: []string{"FLOE_CHILD=1"},
		OnOutput: func(_, line string) { lines <- line }})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case l := <-lines:
		if l != "hello" {
			t.Fatalf("line %q", l)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no output")
	}
	a.stopProcesses()
	select {
	case <-p.Done():
	default:
		t.Fatal("still running")
	}
}
