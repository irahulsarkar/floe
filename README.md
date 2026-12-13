# Floe

Native desktop applications with a **Go backend** and a **C# / XAML user interface**: WinUI 3 on Windows, Uno Platform's Skia renderer for macOS and Linux. No browser engine, no web view, no open port.

```go
type Greeter struct{}

func (*Greeter) Greet(name string) (string, error) { return "Hello, " + name, nil }

func main() {
	app := floe.New(floe.Options{Name: "Hello", Version: "1.0.0"})
	app.Bind(&Greeter{})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
```

```csharp
var message = await services.Greeter.GreetAsync("Ada");   // generated from the Go code
```

## Quick start

Needs Go 1.26+ and the .NET 10 SDK.

```sh
git clone https://github.com/irahulsarkar/floe.git && cd floe
go build -o bin/floe ./cmd/floe      # bin/floe.exe on Windows
bin/floe doctor
bin/floe init Inventory -dir ../Inventory
cd ../Inventory && ../floe/bin/floe dev
```

## Status

| Platform | State |
|---|---|
| Windows x64 (WinUI 3) | Built and run |
| Windows (Skia renderer) | Builds; not run |
| Linux x64 (Skia renderer) | Built on Windows; starts and runs under WSL Ubuntu. Dialogs untried |
| macOS (Skia renderer) | Not yet built or run |

Floe is pre-release: there is no tagged version and the API may change. See [platform support](docs/platforms.md).

## Documentation

- [Getting started](docs/getting-started.md)
- [Go API](docs/go-api.md)
- [C# UI](docs/csharp-ui.md)
- [Command line](docs/cli.md)
- [Packaging](docs/packaging.md)
- [Architecture](docs/architecture.md) and [wire protocol](docs/protocol.md)
- For AI agents: [AGENTS.md](AGENTS.md) and [llms.txt](docs/llms.txt)

## Developing Floe

```sh
go test ./...
dotnet test dotnet/Floe.Runtime.Tests
```
