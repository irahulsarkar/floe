---
title: "Floe platform support"
description: "What is tested in Floe on Windows, Linux and macOS, and what is not."
---
# Platform support

| | Windows x64 WinUI 3 | Windows Skia | Linux x64 | macOS arm64 |
|---|---|---|---|---|
| Release build | Done | Done | Done (from Windows) | Done (GitHub runner) |
| Application and backend start | Done | Not tried | Done | Done |
| Calls and events seen working | Done | Not tried | Done (Ubuntu 24.04 under WSL) | Not tried |
| Second window | Done | Not tried | Seen | Not tried |
| Message dialog | Done | Not tried | Not tried | Not tried |
| File and folder dialogs | Done | Not tried | Not tried | Not tried |
| `floe dev` backend hot swap | Done | Not tried | Not tried | Not tried |
| Delve attach and breakpoint | Done | Not tried | Not tried | Not tried |

Linux has been run only under WSL, not on a Linux desktop. On macOS an automated job checks that the application and backend are still running after 30 seconds; nobody has seen or used the window.

arm64 targets are untried. Linux and macOS use Uno Platform's Skia renderer, which draws its own controls; they are not GTK or SwiftUI controls.

The Go package and .NET runtime have automated tests, run on Windows. The Go code also passes `go vet` for Linux and macOS.

Not available: system tray, notifications, application menus from Go, clipboard, printing, hardware access, web target.
