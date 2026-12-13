package main

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"floe"
)

// Greeting is sent to the UI; floe generates the matching C# record.
type Greeting struct {
	Message string    `json:"message"`
	Number  int       `json:"number"`
	At      time.Time `json:"at"`
}

// Greeter is bound in main: the UI calls it as Services.Greeter.
type Greeter struct {
	app     *floe.App
	mu      sync.Mutex
	history []Greeting
}

// Greet says hello and remembers it.
func (g *Greeter) Greet(name string) (Greeting, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Greeting{}, &floe.Error{Code: "name_required", Message: "Type your name first."}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	next := Greeting{Message: "Hello, " + name + ", from Go.", Number: len(g.history) + 1, At: time.Now()}
	g.history = append(g.history, next)
	return next, nil
}

// History lists the greetings, newest first.
func (g *Greeter) History() []Greeting {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := slices.Clone(g.history)
	slices.Reverse(out)
	return out
}

// Clear forgets the history, after asking with a native dialog.
func (g *Greeter) Clear(ctx context.Context) error {
	button, err := g.app.ShowMessage(ctx, floe.MessageDialog{
		Title: "Clear history?", Message: "This cannot be undone.", Buttons: []string{"Clear", "Keep"},
	})
	if err != nil || button != "Clear" {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.history = nil
	return nil
}

// About opens a second window.
func (g *Greeter) About(ctx context.Context) error {
	_, err := g.app.OpenWindow(ctx, floe.WindowOptions{ID: "about", Page: "about", Title: "About", Width: 420, Height: 240})
	return err
}
