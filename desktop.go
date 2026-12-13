package floe

import "context"

// MainWindow is the ID of the window the application starts with.
const MainWindow = "main"

// WindowOptions describes a window to open.
type WindowOptions struct {
	ID    string `json:"id"`
	Page  string `json:"page"` // the name the UI registered the page under
	Title string `json:"title,omitempty"`
	// Width and Height are in pixels; zero leaves the system's choice.
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
}

// Window is a handle on one window of the UI.
type Window struct {
	app *App
	ID  string
}

// Window returns the handle for a window. MainWindow is always there.
func (a *App) Window(id string) Window { return Window{a, id} }

// OpenWindow opens a window, or brings it forward if one with that ID is open.
func (a *App) OpenWindow(ctx context.Context, o WindowOptions) (Window, error) {
	return a.Window(o.ID), a.Host(ctx, "window.open", o, nil)
}

// Quit closes every window and ends the application, without asking OnCloseRequested.
func (a *App) Quit(ctx context.Context) error { return a.Host(ctx, "app.quit", nil, nil) }

func (w Window) do(ctx context.Context, op string, extra map[string]any) error {
	args := map[string]any{"id": w.ID}
	for k, v := range extra {
		args[k] = v
	}
	return w.app.Host(ctx, "window."+op, args, nil)
}

func (w Window) SetTitle(ctx context.Context, title string) error {
	return w.do(ctx, "title", map[string]any{"title": title})
}
func (w Window) Resize(ctx context.Context, width, height int) error {
	return w.do(ctx, "resize", map[string]any{"width": width, "height": height})
}
func (w Window) Minimize(ctx context.Context) error { return w.do(ctx, "minimize", nil) }
func (w Window) Maximize(ctx context.Context) error { return w.do(ctx, "maximize", nil) }
func (w Window) Restore(ctx context.Context) error  { return w.do(ctx, "restore", nil) }
func (w Window) Focus(ctx context.Context) error    { return w.do(ctx, "focus", nil) }
func (w Window) Close(ctx context.Context) error    { return w.do(ctx, "close", nil) }

// MessageDialog is a question for the user. With no Buttons it has a single "OK".
type MessageDialog struct {
	Window  string   `json:"window,omitempty"`
	Title   string   `json:"title"`
	Message string   `json:"message"`
	Buttons []string `json:"buttons,omitempty"` // at most three; the first is the default
}

// FileFilter limits a file dialog to some extensions, written as ".txt".
type FileFilter struct {
	Name       string   `json:"name"`
	Extensions []string `json:"extensions"`
}

// FileDialog configures the open, save and folder dialogs.
type FileDialog struct {
	Window   string       `json:"window,omitempty"`
	Filters  []FileFilter `json:"filters,omitempty"`
	Multiple bool         `json:"multiple,omitempty"` // open only
	FileName string       `json:"fileName,omitempty"` // save only: the suggested name
}

// ShowMessage returns the label of the button pressed, or "" if the dialog was dismissed.
func (a *App) ShowMessage(ctx context.Context, d MessageDialog) (string, error) {
	var button string
	err := a.Host(ctx, "dialog.message", d, &button)
	return button, err
}

// OpenFiles returns the chosen paths, none if the user cancelled.
func (a *App) OpenFiles(ctx context.Context, d FileDialog) ([]string, error) {
	var paths []string
	err := a.Host(ctx, "dialog.openFile", d, &paths)
	return paths, err
}

// SaveFile returns the chosen path, "" if the user cancelled.
func (a *App) SaveFile(ctx context.Context, d FileDialog) (string, error) {
	var path string
	err := a.Host(ctx, "dialog.saveFile", d, &path)
	return path, err
}

// PickFolder returns the chosen folder, "" if the user cancelled.
func (a *App) PickFolder(ctx context.Context, d FileDialog) (string, error) {
	var path string
	err := a.Host(ctx, "dialog.pickFolder", d, &path)
	return path, err
}
