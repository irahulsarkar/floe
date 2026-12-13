---
title: "Package a Go desktop app"
description: "Package Floe applications for Windows, Linux and macOS as self-contained folders."
---
# Packaging

```sh
floe build                      # this computer
floe build -target linux-x64
floe build -skia                # Windows, without WinUI 3
```
The output in `dist/<rid>` is a self-contained folder: the UI program plus `backend/backend(.exe)`. Copy the whole folder. The backend is built with `CGO_ENABLED=0`, so a Go package that needs cgo will not build.

For `osx-*` targets the output is `<Name>.app`. For Linux and macOS targets built on Windows, run `chmod +x` on both programs on the target machine.

**Not provided:** installers (MSIX, MSI, DMG, DEB, RPM, AppImage), code signing, notarisation and automatic updates.
