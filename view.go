package floe

import (
	"encoding/json"

	"floe/ui"
)

type mounted struct {
	view func() *ui.Node
	tree *ui.Node // what the renderer is showing; nil until it has asked
}

// Mount gives a window a user interface written in Go. view is called to describe it: once when the window appears,
// and again after each of its events and each Refresh, and only the differences are sent.
//
// view and the event handlers run while the interface is locked, one at a time: they must not call Refresh, and must
// not wait for a dialog (start a goroutine, and Refresh when it has answered).
func (a *App) Mount(window string, view func() *ui.Node) {
	a.views.Lock()
	defer a.views.Unlock()
	if a.windows == nil {
		a.windows = map[string]*mounted{}
		a.On("ui.ready", a.viewReady)
		a.On("ui.event", a.viewEvent)
	}
	a.windows[window] = &mounted{view: view}
}

// Refresh redraws every window after state has changed outside an event handler. It is safe from any goroutine.
func (a *App) Refresh() {
	a.views.Lock()
	defer a.views.Unlock()
	a.refreshLocked()
}

func (a *App) refreshLocked() {
	for window, m := range a.windows {
		if m.tree == nil {
			continue
		}
		next := a.describe(window, m)
		if next == nil {
			continue
		}
		patches := ui.Diff(m.tree, next)
		m.tree = next // even with no patches: the handlers are the new ones
		if len(patches) > 0 {
			a.send("ui.patch", map[string]any{"window": window, "patches": patches})
		}
	}
}

func (a *App) describe(window string, m *mounted) *ui.Node {
	root := m.view()
	if err := ui.Prepare(root); err != nil {
		a.log.Error("window not drawn", "window", window, "error", err)
		return nil
	}
	return root
}

func (a *App) send(name string, payload any) {
	if err := a.Emit(name, payload); err != nil {
		a.log.Error("could not reach the renderer", "error", err)
	}
}

// viewReady answers a renderer that has nothing on screen yet for a window.
func (a *App) viewReady(payload json.RawMessage) {
	var window string
	if json.Unmarshal(payload, &window) != nil {
		return
	}
	a.views.Lock()
	defer a.views.Unlock()
	m := a.windows[window]
	if m == nil {
		return
	}
	if m.tree = a.describe(window, m); m.tree != nil {
		a.send("ui.render", map[string]any{"window": window, "schemaVersion": ui.SchemaVersion, "root": m.tree})
	}
}

// viewEvent runs the handler registered for something the user did. A renderer can reach nothing but those.
func (a *App) viewEvent(payload json.RawMessage) {
	var e struct {
		Window, Key, Event string
		Value              any
	}
	if json.Unmarshal(payload, &e) != nil {
		return
	}
	a.views.Lock()
	defer a.views.Unlock()
	m := a.windows[e.Window]
	if m == nil {
		return
	}
	node := ui.Find(m.tree, e.Key)
	if node == nil {
		return // the control has gone since
	}
	// The control already shows what the user did; without this the diff would miss a handler rejecting it.
	if e.Event == "change" {
		switch v := e.Value.(type) {
		case string:
			node.Props["value"] = v
		case bool:
			node.Props["checked"] = v
		}
	}
	// A failing handler must not leave the screen behind the state it got to.
	defer a.refreshLocked()
	node.Handle(e.Event, e.Value)
}
