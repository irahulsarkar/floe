---
title: "Install Floe and create a Go desktop app"
description: "Install Floe, create a desktop application with Go and XAML, and run it step by step."
---
# Getting started

## Requirements
- Go 1.26 or newer
- .NET 10 SDK
- Windows 10 1809 or newer for WinUI 3 applications
- About 2 GB of NuGet packages, downloaded on the first build

## Install
There are no released binaries or a published module yet, so work from a clone:

```sh
git clone https://github.com/irahulsarkar/floe.git
cd floe
go build -o bin/floe ./cmd/floe      # use bin/floe.exe on Windows
bin/floe doctor
```

## Create an application
```sh
bin/floe init Inventory -dir ../Inventory
```
The name must be PascalCase. The application refers to your Floe clone by relative path, so keep the two where they are, or edit the `replace` line in `backend/go.mod` and the references in `frontend/*.csproj`. Set `FLOE_HOME` if `floe` cannot find its clone.

```
Inventory/
  floe.json              name, id, version
  backend/               your Go program
  frontend/              your XAML pages
    Generated/           C# written from the Go services
```

## Run it
```sh
cd ../Inventory
../floe/bin/floe dev
```
Save a `.go` file and the running window switches to the new backend. Save a `.cs` or `.xaml` file and the UI rebuilds and restarts.

## Add a method
1. In Go, add an exported method to a bound struct:
```go
func (g *Greeter) Count() int { return len(g.history) }
```
2. Run `floe generate` (`floe dev` does this for you).
3. Call it from C#:
```csharp
long n = await _services.Greeter.CountAsync();
```

## Troubleshooting
- **`UNOB0019: The DevServer package is intended for development builds only`** during `floe build`: run it again. This was seen once, on a first build with the project open in an editor, and has not been reproduced.
- **"this is the backend of …; start it through its user interface"**: the Go program was run by hand. Use `floe dev`.
- **The window shows an error instead of your page**: it includes the backend's last lines of standard error.
