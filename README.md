<p align="center"><img src="docs/assets/brand/floe.svg" alt="Floe logo" width="96" height="96"></p>

<h1 align="center">Floe: native desktop apps with Go</h1>

<p align="center">A Go desktop framework with a real XAML interface (WinUI 3 on Windows), typed Go bindings for C#, and no web view.</p>

## What is Floe?

Floe is a framework for building **desktop applications in Go (Golang)** with a **native user interface**. You write your logic in Go and your screens in XAML. Floe connects the two.

- **The interface is native XAML.** WinUI 3 controls on Windows; [Uno Platform](https://platform.uno/) draws the same pages on Linux and macOS.
- **There is no browser engine.** No Electron, no Chromium, no WebView.
- **There is no open port.** The Go program runs as a child of the UI and they talk over private pipes.
- **The C# is typed and generated.** Add a method in Go and call it from C#.

It suits tools, internal business software and utilities where the work belongs in Go and the app should look and behave like a desktop app.

## How is it used?

**1. Write a service in Go.**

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

**2. Call it from your XAML page.** The `GreetAsync` method is generated for you.

```csharp
Result.Text = await services.Greeter.GreetAsync(NameBox.Text);
```

**3. Run and package.**

```sh
floe dev      # run, and reload as you edit
floe build    # a self-contained folder in dist/
```

From Go you can also open windows, show message and file dialogs, send events to the UI and supervise child processes.

## Install

You need [Go 1.26 or newer](https://go.dev/dl/), the [.NET 10 SDK](https://dotnet.microsoft.com/download) and Git.

```sh
git clone https://github.com/irahulsarkar/floe.git
cd floe
go install ./cmd/floe
floe doctor
```

Keep the cloned folder: your applications are built against it. If your terminal cannot find `floe`, add the folder shown by `go env GOPATH`, plus `/bin`, to your `PATH`.

## Installing with an AI agent

You can ask a coding agent (Claude Code, Cursor, Codex and the like) to set Floe up for you. Give it this:

> Install Floe by following "Installing with an AI agent" in https://github.com/irahulsarkar/floe and create an app called Inventory.

The rest of this section is written to the agent. Floe is free for building applications, including commercial ones, but its [license](LICENSE) does not allow using its code to make another framework.

### Step 1: See what is already there

```sh
git --version
go version          # needs 1.26 or newer
dotnet --version    # needs 10.0 or newer
```

### Step 2: Install what is missing, after asking

These change the person's computer, so tell them what you want to install and wait for a yes.

| System | Command |
|---|---|
| Windows | `winget install Git.Git GoLang.Go Microsoft.DotNet.SDK.10` |
| macOS | `brew install git go` and `brew install --cask dotnet-sdk` |
| Linux | Use the official instructions for [Go](https://go.dev/doc/install) and [.NET](https://learn.microsoft.com/dotnet/core/install/linux) |

Open a new terminal afterwards, so the new programs are found.

### Step 3: Fetch Floe

Put it somewhere permanent, not in a temporary folder.

```sh
git clone https://github.com/irahulsarkar/floe.git
cd floe
```

`go install github.com/...@latest` does **not** work for Floe. Always clone.

### Step 4: Install the command

```sh
go install ./cmd/floe
floe doctor
```

Every line of `floe doctor` should say `ok`. If the shell cannot find `floe`, run it by its full path: the `bin` folder inside `go env GOPATH`.

### Step 5: Create the application

Go back to where the person keeps their projects, then:

```sh
cd ..
floe init Inventory
cd Inventory
```

The name starts with a capital letter and has only letters and digits. You now have `backend/` (Go), `frontend/` (XAML and C#) and an `AGENTS.md` with the rules for working in this project. Read it before changing code.

### Step 6: Build it, to prove it works

```sh
floe build
```

The first build downloads about 4 GB of .NET packages and can take several minutes. It is working, so give it time. Success ends with `Built <folder>`.

### Step 7: Hand over

Tell the person where the app is and how to run it:

```sh
floe dev
```

`floe dev` keeps running until the window is closed, so do not start it as a blocking command yourself. Say plainly what you did, what you installed and anything that failed.

### If something goes wrong

| You see | Do this |
|---|---|
| `floe: command not found` | Add `$(go env GOPATH)/bin` to `PATH`, or use the full path |
| `cannot find the floe repository` | Set `FLOE_HOME` to the cloned folder |
| `UNOB0019` during a build | Run `floe build` once more |
| Anything about disk space | Free some space; packages and builds need several GB |

## Floe, Wails and Electron

| | Floe | Wails | Electron |
|---|---|---|---|
| Backend | Go | Go | JavaScript (Node.js) |
| Interface | XAML controls | HTML in the system web view | HTML in bundled Chromium |
| You write the UI in | XAML and C# | Web technologies | Web technologies |

Choose Wails or Electron if you want to build the interface with web technologies. Choose Floe if you want XAML controls.

## Platform status

| Platform | State |
|---|---|
| Windows x64 (WinUI 3) | Built and used |
| Linux x64 | Starts and runs under WSL Ubuntu. Dialogs untried |
| macOS arm64 | Builds and starts in CI. The window has not been seen or used |

Floe is pre-release: there is no tagged version and the API may change. Details are in [platform support](docs/platforms.md).

## Documentation

- [Getting started](docs/getting-started.md)
- [Go API](docs/go-api.md)
- [C# UI](docs/csharp-ui.md)
- [Command line](docs/cli.md)
- [Packaging](docs/packaging.md)
- [Architecture](docs/architecture.md) and [wire protocol](docs/protocol.md)
- For AI agents: [llms.txt](docs/llms.txt), and [AGENTS.md](AGENTS.md) for working on Floe itself

## Developing Floe

```sh
go test ./...
dotnet test dotnet/Floe.Runtime.Tests
```

## License

Copyright © 2026 Rahul Sarkar. **All rights reserved.** Floe is free to use: build and sell your own applications with it. You may not use its code to make another framework, SDK or toolkit, or redistribute Floe itself. See [LICENSE](LICENSE).

## Author

Created by Rahul Sarkar ([@irahulsarkar](https://github.com/irahulsarkar)).
