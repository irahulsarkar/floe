---
title: Platform support
---
# Platform support

| | Windows x64 WinUI 3 | Windows Skia | Linux | macOS |
|---|---|---|---|---|
| Release build | Done | Done | Not tried there | Not tried there |
| Run: calls, events, second window, message dialog | Done | Not tried | Not tried | Not tried |
| File and folder dialogs | Not tried | Not tried | Not tried | Not tried |
| `floe dev` backend hot swap | Done | Not tried | Not tried | Not tried |

arm64 targets are untried. Linux and macOS use Uno Platform's Skia renderer, which draws its own controls; they are not GTK or SwiftUI controls.

The Go package and .NET runtime have automated tests, run on Windows. The Go code also passes `go vet` for Linux and macOS.

Not available: system tray, notifications, application menus from Go, clipboard, printing, hardware access, web target.
