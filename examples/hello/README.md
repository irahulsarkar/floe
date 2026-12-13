# Hello

A floe application: a Go backend with a native XAML user interface.

```
floe dev        # run it
floe build      # package it into dist/
```

- `backend/`: Go. Exported methods of bound services are callable from C#.
- `frontend/`: C# and XAML. `Generated/` is written by `floe generate`; do not edit it.
