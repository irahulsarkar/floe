# Instructions for AI agents working on Floe

Floe is a desktop framework: a Go backend run as a child process of a C#/XAML UI. Read docs/architecture.md before changing the protocol.

## Layout
- `*.go` (root): the public Go package `floe`.
- `cmd/floe/`: the CLI. `cmd/floe/template/` is what `floe init` writes (delimiters are `[[ ]]`).
- `internal/protocol/`: wire format. Its C# twin is `dotnet/Floe.Runtime/Protocol.cs`; change both together.
- `internal/codegen/`: writes the C# client from bound Go methods.
- `internal/proc/`: process trees (job objects on Windows, process groups elsewhere).
- `dotnet/Floe.Runtime/`: UI-independent C# client. Tested.
- `dotnet/Floe.Desktop/`: windows and dialogs, compiled into each app as source. No unit tests.
- `ui/`: experimental Go UI tree for a future framework (GoNative). No renderer uses it yet.
- `examples/hello/`: output of `floe init`; regenerate it after changing templates.

## Checks
```sh
go vet ./... && go test ./...
GOOS=linux go vet ./... && GOOS=darwin go vet ./...
dotnet test dotnet/Floe.Runtime.Tests
cd examples/hello && ../../bin/floe build      # compiles the WinUI application
```

## Rules
- Floe is under its own license (LICENSE): its code must not be copied into another framework.
- The backend's standard output carries the protocol. Never write to it directly.
- Do not claim a platform works unless it was built and run there.
- `Generated/Backend.g.cs` is written by `floe generate`; never edit it.
- No third-party Go dependencies.

## Using Floe in an application
See docs/llms.txt.
