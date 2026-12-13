---
title: "How Floe connects Go to a native UI"
description: "Floe architecture: a Go backend process and a C# XAML interface talking over private pipes."
---
# Architecture

<div data-flow><p>The diagram needs JavaScript. In short: XAML page → FloeBackend → stdin → floe.App → your Go code, and back over stdout.</p></div>

The UI starts the backend as a child and talks over its standard input and output. Those pipes belong to the two processes, so there is no port or socket for another program to connect to. The backend exits when its input closes.

Calls run concurrently, each on a goroutine. Events in each direction keep their order.

Business logic belongs in Go. C# holds presentation and operating-system integration.
