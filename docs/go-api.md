---
title: "Floe Go API reference"
description: "Go bindings, events, windows, native dialogs, child processes and type mapping in Floe."
---
{% raw %}
# Go API (package `floe`)

## Application and lifecycle
```go
app := floe.New(floe.Options{Name: "Hello", Version: "1.0.0"})  // first thing in main
app.OnStartup(func(ctx context.Context) error { return openDatabase(ctx) })
app.OnShutdown(func() { closeDatabase() })
err := app.Run()
```
`New` takes over standard output for the protocol; `fmt.Println` then goes to standard error, which the UI collects. `ctx` given to `OnStartup` is cancelled when the application ends. An error from `OnStartup` is shown in the UI. When the UI closes, running calls get 5 seconds to finish.

## Bindings
`app.Bind(&Service{})` exposes every exported method as `Service.Method`. A method may take a `context.Context` first, then JSON-decodable parameters, and return nothing, `T`, `error`, or `(T, error)`. Other shapes panic at start-up. The context is cancelled if the UI cancels the call.

Return `&floe.Error{Code: "name_required", Message: "Type your name."}` to give the UI a code to branch on. Other errors arrive with code `error`. A panic is caught and arrives as `panic`. Error messages reach the UI unchanged, so do not put secrets in them.

Exposing a method is the only authorisation: anything bound can be called by the UI.

## Events
```go
app.Emit("progress", 40)                                   // Go to UI
app.On("note", func(payload json.RawMessage) { ... })      // UI to Go
```
Handlers given to `On` run one at a time, in order. The UI runtime sends `floe.window.closed` and `floe.window.focused` with the window ID. `Emit` does nothing before `Run` has connected.

## Windows
The main window's ID is `floe.MainWindow`.

```go
w, err := app.OpenWindow(ctx, floe.WindowOptions{ID: "about", Page: "about", Title: "About", Width: 420, Height: 240})
w.SetTitle(ctx, "…"); w.Resize(ctx, 800, 600); w.Minimize(ctx); w.Maximize(ctx); w.Restore(ctx); w.Focus(ctx); w.Close(ctx)
app.Quit(ctx)
app.OnCloseRequested(func(ctx context.Context, window string) bool { return !unsaved })
```
`Page` is a name the C# side registered with `RegisterPage`. `OnCloseRequested` returning `false` keeps the window open; it may show a dialog. `Quit` does not ask.

## Dialogs
```go
button, err := app.ShowMessage(ctx, floe.MessageDialog{Title: "Delete?", Message: "…", Buttons: []string{"Delete", "Keep"}})
paths, err := app.OpenFiles(ctx, floe.FileDialog{Multiple: true, Filters: []floe.FileFilter{{Name: "Text", Extensions: []string{".txt"}}}})
path, err := app.SaveFile(ctx, floe.FileDialog{FileName: "report.csv"})
dir, err := app.PickFolder(ctx, floe.FileDialog{})
```
A cancelled file dialog returns an empty result and no error. On Windows, `SaveFile` creates an empty file at the chosen path. A message dialog takes up to three buttons; dismissing it returns the last one.

Window and dialog calls return `floe.ErrNoUI` before the application is ready, including inside `OnStartup`.

`app.Host(ctx, method, args, &result)` calls a handler the UI registered with `backend.Handle`.

## Child processes
```go
p, err := app.Start(floe.Command{Path: "ffmpeg", Args: args, OnOutput: func(stream, line string) { ... }})
err = p.Wait()
p.Stop()
```
The process and its descendants are ended when the application ends.

## HTTP
`app.HandleHTTP(handler)` lets the UI call an `http.Handler` with a normal `HttpClient`, in process. Requests and responses cross whole (limit 256 MiB); there is no streaming.

## Type mapping
| Go | C# |
|---|---|
| `bool`, `string` | `bool`, `string` |
| `int`, `int64` / `uint`, `uint64` | `long` / `ulong` |
| `int32`, `int16`, `int8` | `int`, `short`, `sbyte` |
| `float64`, `float32` | `double`, `float` |
| `time.Time` | `DateTimeOffset` |
| `[]T` | `List<T>?` |
| `[]byte` | `byte[]?` |
| `map[K]V` | `Dictionary<string, V>?` |
| struct | `record` |
| `*T` | `T?` |
| custom `json.Marshaler`, other | `JsonElement` |
{% endraw %}
