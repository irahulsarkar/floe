---
title: "floe command line reference"
description: "floe init, generate, dev, build and doctor: hot reload, debugging and targets."
---
# The `floe` command

| Command | What it does |
|---|---|
| `floe init <Name> [-dir path]` | Create an application |
| `floe generate` | Write `frontend/Generated/Backend.g.cs` |
| `floe dev [-skia] [-debug] [-trace]` | Build, run, and reload on change |
| `floe build [-target rid] [-skia]` | Package into `dist/<rid>` |
| `floe doctor` | Check the tools needed |

Targets: `win-x64`, `win-arm64`, `linux-x64`, `linux-arm64`, `osx-x64`, `osx-arm64`. Windows targets use WinUI 3 unless `-skia` is given.

## Debugging
`floe dev -debug` builds the backend without optimisation. Its process ID is logged as `backend started pid=…`. In VS Code, use **Attach to Go backend** or **Attach to C# UI** (in the generated `.vscode/launch.json`), or run `dlv attach <pid>`. A Go change starts a new process, so attach again.

`-trace` logs the type, name and size of every message the backend receives. It does not log contents.

## Reloading
A change under `backend/` builds a new backend and swaps it under the open window. If the change alters the generated C#, the UI restarts instead. A change under `frontend/` restarts the UI. A build error leaves the running application as it is. XAML is not patched in place.

## Environment variables
| Variable | Meaning |
|---|---|
| `FLOE_HOME` | Where the Floe clone is |
| `FLOE_BACKEND` | Backend program the UI should run |
| `FLOE_TRACE` | Log received messages |
