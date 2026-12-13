---
title: "Build the XAML interface in C#"
description: "Use WinUI 3 XAML with a Go backend: FloeBackend, generated clients, windows and dialogs."
---
# The C# side

The UI is ordinary XAML, so every WinUI control is available. `floe init` writes the start-up code.

```csharp
var backend = await FloeBackend.StartAsync(new FloeOptions { Log = Console.Error.WriteLine });
var desktop = new FloeDesktop(backend);                 // windows, dialogs, close requests
desktop.RegisterPage("about", () => new AboutPage());
desktop.Attach(FloeDesktop.MainWindow, window);
var services = new Services.Backend(backend);           // generated
```

## `FloeBackend`
| Member | Purpose |
|---|---|
| `InvokeAsync<T>(method, args)` | Call a method by name; generated code uses it |
| `On<T>(event, handler)` | Listen for `app.Emit`; dispose to stop |
| `EmitAsync(event, payload)` | Send to `app.On` |
| `Handle(method, handler)` | Answer `app.Host` |
| `CreateHttpClient()` | Call the Go `http.Handler` |
| `Exited` | The backend died |
| `RestartAsync()` | Start it again |
| `Reloaded` | A new backend process took over; read your data again |

Events, host requests, `Exited` and `Reloaded` are raised on the thread that called `StartAsync`.

A failed call throws `FloeException`, whose `Code` is the Go `floe.Error` code. Every generated method takes a `CancellationToken`.

The backend's memory is lost when it restarts or reloads. Keep anything that matters on disk.
