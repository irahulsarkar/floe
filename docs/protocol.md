---
title: "Floe wire protocol"
description: "The frame format Floe uses between the Go backend and the native UI."
---
# Wire protocol, version 1

Each frame is: header length (uint32, little endian), body length (uint32, little endian), JSON header, raw body. Limits: header 1 MiB, body 256 MiB.

Header fields: `t` (type), `id`, `method`, `path`, `status`, `headers`, `name`, `code`, `message`, `protocol`, `version`.

| Type | Direction | Body |
|---|---|---|
| `ready` | Go → UI | none; carries `protocol`, `name`, `version` |
| `fatal` | Go → UI | none; `message` says why start-up failed |
| `call` | UI → Go | JSON array of arguments |
| `result` | Go → UI | JSON value |
| `error` | Go → UI | none; `code`, `message` |
| `http` / `response` | UI → Go / Go → UI | raw bytes |
| `cancel` | UI → Go | none |
| `event` | both | JSON value |
| `host` | Go → UI | JSON arguments; `method` |
| `reply` / `hosterror` | UI → Go | JSON value / none |
| `shutdown` | UI → Go | none |

Request IDs are unique per direction. The backend is started with `FLOE_TRANSPORT=stdio`. The version changes only when the two sides can no longer understand each other.
