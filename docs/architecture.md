---
title: "How Floe connects Go to a native UI"
description: "Floe architecture: a Go backend process and a C# XAML interface talking over private pipes."
---
# Architecture

```
┌──────────────── UI process (C#) ───────────────┐      ┌──── backend process (Go) ────┐
│ XAML pages → generated services → FloeBackend  │ ───▶ │ stdin   floe.App → your code │
│ FloeDesktop (windows, dialogs)                 │ ◀─── │ stdout                       │
└────────────────────────────────────────────────┘      └──────────────────────────────┘
```

The UI starts the backend as a child and talks over its standard input and output. Those pipes belong to the two processes, so there is no port or socket for another program to connect to. The backend exits when its input closes.

Calls run concurrently, each on a goroutine. Events in each direction keep their order.

Business logic belongs in Go. C# holds presentation and operating-system integration.
