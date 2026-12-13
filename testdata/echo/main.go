// A small backend the .NET runtime's tests drive.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"floe"
)

type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type Echo struct{ app *floe.App }

func (*Echo) Text(s string) string { return s }
func (*Echo) Add(a, b Point) Point { return Point{a.X + b.X, a.Y + b.Y} }
func (*Echo) Fail() error          { return &floe.Error{Code: "nope", Message: "not today"} }
func (*Echo) Noisy()               { fmt.Println("this must not corrupt the protocol") }
func (*Echo) Die()                 { log.Print("dying on purpose"); os.Exit(3) }
func (e *Echo) Ping(n int) error   { return e.app.Emit("pong", n) }
func (*Echo) PID() int             { return os.Getpid() }
func (e *Echo) Ask(ctx context.Context, title string) (string, error) {
	return e.app.ShowMessage(ctx, floe.MessageDialog{Title: title})
}
func (*Echo) Sleep(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Minute):
		return nil
	}
}

func main() {
	app := floe.New(floe.Options{Name: "echo", Version: "1.2.3"})
	app.Bind(&Echo{app: app})
	app.HandleHTTP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", r.Header.Get("Content-Type"))
		w.Header().Set("X-Path", r.URL.RequestURI())
		w.Write(body)
	}))
	app.On("note", func(p json.RawMessage) { _ = app.Emit("noted", p) })
	app.OnStartup(func(context.Context) error {
		if os.Getenv("ECHO_FAIL") != "" {
			return errors.New("could not open the database")
		}
		return nil
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
