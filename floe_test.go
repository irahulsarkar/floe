package floe

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"floe/internal/protocol"
)

type Item struct {
	Name  string  `json:"name"`
	Price float64 `json:"unit_price"`
	Tags  []string
}

type Shop struct{ started chan struct{} }

func (s *Shop) Add(a, b int) int                  { return a + b }
func (s *Shop) Find(query string) ([]Item, error) { return []Item{{Name: query}}, nil }
func (s *Shop) Fail() error                       { return &Error{Code: "out_of_stock", Message: "none left"} }
func (s *Shop) Boom()                             { panic("boom") }
func (s *Shop) Wait(ctx context.Context) error {
	s.started <- struct{}{}
	<-ctx.Done()
	return ctx.Err()
}

type client struct {
	t   *testing.T
	w   *protocol.Writer
	r   io.Reader
	end func() error
}

func connect(t *testing.T, a *App) *client {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- a.serve(context.Background(), inR, outW) }()
	c := &client{t: t, w: protocol.NewWriter(inW), r: outR, end: func() error { inW.Close(); return <-done }}
	if h, _ := c.next(); h.Type != protocol.Ready || h.Protocol != protocol.Version {
		t.Fatalf("first frame %+v", h)
	}
	return c
}

func (c *client) send(h protocol.Header, body string) {
	c.t.Helper()
	if err := c.w.Write(h, []byte(body)); err != nil {
		c.t.Fatal(err)
	}
}

func (c *client) next() (protocol.Header, string) {
	c.t.Helper()
	h, b, err := protocol.Read(c.r)
	if err != nil {
		c.t.Fatal(err)
	}
	return h, string(b)
}

func newShop() (*App, *Shop) {
	a := New(Options{Name: "test"})
	s := &Shop{started: make(chan struct{}, 1)}
	a.Bind(s)
	return a, s
}

func TestCalls(t *testing.T) {
	a, _ := newShop()
	c := connect(t, a)
	for _, tc := range []struct{ method, args, typ, code, body string }{
		{"Shop.Add", "[2,3]", protocol.Result, "", "5"},
		{"Shop.Find", `["soap"]`, protocol.Result, "", `[{"name":"soap","unit_price":0,"Tags":null}]`},
		{"Shop.Fail", "[]", protocol.Error, "out_of_stock", ""},
		{"Shop.Boom", "[]", protocol.Error, "panic", ""},
		{"Shop.Add", "[1]", protocol.Error, "bad_request", ""},
		{"Shop.Add", `["a","b"]`, protocol.Error, "bad_request", ""},
		{"Shop.Nope", "[]", protocol.Error, "not_found", ""},
	} {
		c.send(protocol.Header{Type: protocol.Call, ID: 7, Method: tc.method}, tc.args)
		h, body := c.next()
		if h.Type != tc.typ || h.Code != tc.code || h.ID != 7 || body != tc.body {
			t.Errorf("%s %s: got %+v %q", tc.method, tc.args, h, body)
		}
	}
	if err := c.end(); err != nil {
		t.Fatal(err)
	}
}

func TestCancel(t *testing.T) {
	a, s := newShop()
	c := connect(t, a)
	c.send(protocol.Header{Type: protocol.Call, ID: 1, Method: "Shop.Wait"}, "[]")
	<-s.started
	c.send(protocol.Header{Type: protocol.Cancel, ID: 1}, "")
	if h, _ := c.next(); h.Code != "cancelled" {
		t.Fatalf("got %+v", h)
	}
	if err := c.end(); err != nil {
		t.Fatal(err)
	}
}

func TestHTTPInProcess(t *testing.T) {
	a, _ := newShop()
	a.HandleHTTP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Seen", r.Method+" "+r.URL.RequestURI()+" "+r.Host+" "+r.RemoteAddr)
		w.WriteHeader(http.StatusCreated)
		w.Write(b)
	}))
	c := connect(t, a)
	big := strings.Repeat("x", 5<<20)
	go c.send(protocol.Header{Type: protocol.HTTP, ID: 2, Method: "POST", Path: "/api/items?q=1"}, big)
	h, body := c.next()
	if h.Status != 201 || body != big {
		t.Fatalf("status %d, %d bytes", h.Status, len(body))
	}
	if got := h.Headers["X-Seen"][0]; got != "POST /api/items?q=1 app.localhost 127.0.0.1:0" {
		t.Fatalf("handler saw %q", got)
	}
	if err := c.end(); err != nil {
		t.Fatal(err)
	}
}

func TestStartupFailureReachesTheUI(t *testing.T) {
	a := New(Options{Name: "test"})
	a.OnStartup(func(context.Context) error { return errors.New("database is locked") })
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- a.serve(context.Background(), strings.NewReader(""), outW) }()
	h, _, err := protocol.Read(outR)
	if err != nil || h.Type != protocol.Fatal || h.Message != "database is locked" {
		t.Fatalf("%+v %v", h, err)
	}
	if <-done == nil {
		t.Fatal("serve should report the failure")
	}
}

type bad struct{}

func (bad) unused() {}

type Variadic struct{}

func (*Variadic) Sum(...int) int { return 0 }

func TestBindRejectsWhatCannotWork(t *testing.T) {
	a := New(Options{Name: "test"})
	for _, s := range []any{bad{}, 3, &Variadic{}} {
		if err := a.bind(s); err == nil {
			t.Errorf("%T was accepted", s)
		}
	}
}
