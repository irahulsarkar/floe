# Instructions for AI agents

This application uses Floe: a Go backend in `backend/` and a XAML UI in `frontend/`.

## Commands
floe init <Name> | floe generate | floe dev [-debug] [-trace] | floe build [-target rid] [-skia] | floe doctor

## Rules when writing Floe applications
1. Put logic in Go. Bind a struct pointer: app.Bind(&Service{}).
2. Methods: optional context.Context first; return nothing, T, error, or (T, error).
3. After changing Go signatures run `floe generate`, then call services.Service.MethodAsync(...) in C#.
4. Never write to stdout from Go except through the framework; log to stderr.
5. Return &floe.Error{Code, Message} for failures the UI branches on; catch FloeException in C#.
6. Window/dialog calls fail with floe.ErrNoUI inside OnStartup.
7. Dispose backend.On subscriptions when a page unloads, and reload data on backend.Reloaded.
8. Persist state on disk: the backend process is replaced on reload.
9. There is no tray, notification, clipboard, printing or web API. Do not invent one.
10. The `ui` Go package is experimental and renders nothing; write UI in XAML.

Full documentation is in the `docs/` folder of the Floe clone.
