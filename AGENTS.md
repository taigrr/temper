# AGENTS.md

## Overview

`github.com/taigrr/temper/v2` reads USB TEMPer thermometers on Linux and
macOS. The only dependency is `github.com/taigrr/hidraw/v2` (Linux hidraw
discovery and I/O).

## Layout

- `doc.go` — package documentation.
- `temper.go` — `Temper`, `Open`, `Read`, `Close`, `Path`, `ErrClosed`.
- `find.go` — `Find`, `Paths`, `ProbeTimeout`.
- `temperature.go` — `Temperature` (Celsius, with `Fahrenheit()`).
- `protocol.go` — request bytes, supported USB IDs, response decoding.
- `internal/hid` — platform transport behind the `hid.Device` interface:
  - `hid_linux.go` — discovery via `hidraw.Devices()` by VID/PID plus legacy
    `/dev/temper*` symlinks; I/O via `hidraw.Device` (`stream.go`).
  - `hid_darwin.go` — cgo IOKit backend (`darwin && cgo`).
  - `hid_other.go` — stub returning `ErrUnsupported` (wraps
    `errors.ErrUnsupported`), including macOS with `CGO_ENABLED=0`.
- `examples/read` — runnable example.

## Commands

```sh
go build ./... && go vet ./... && go test -race ./... && staticcheck ./...
GOOS=linux go vet ./... && GOOS=linux staticcheck ./...
GOOS=windows go vet ./... && CGO_ENABLED=0 go vet ./...
```

Tests need no hardware: the root package uses a fake `hid.Device`, and
`internal/hid` exercises the stream transport over a unix socketpair.

## Non-obvious details

- **Protocol**: write `{0x00, 0x01, 0x80, 0x33, 0x01, 0, 0, 0, 0}` (leading
  byte is report ID 0), read 8 bytes, bytes 2-3 are a signed big-endian
  value in hundredths of °C.
- **Keyboard guard**: some TEMPers expose a keyboard interface; probing it
  types phantom keystrokes. Linux skips hidraw nodes with a sysfs `input`
  child (`Hidraw.HasInput`); macOS only accepts vendor usage pages
  (`>= 0xFF00`). Do not remove these checks.
- **Cancellation**: Linux cancels via file deadlines (hidraw is pollable).
  macOS pumps the run loop in 10ms slices on a locked OS thread and checks
  the context between slices; `IOHIDDeviceSetReport` itself is synchronous.
- **Stale reports**: before each request both backends discard queued input
  reports (late replies to cancelled requests), otherwise readings lag by one.
- **ReadTimeout** (2s) applies when `Read`'s context has no deadline, so an
  unresponsive device can't hold the lock (and block `Close`) forever.
- **macOS paths** are `IOService:<hex registry entry id>`.
- `Open` returns nil on error; `Close` is nil-safe and idempotent; `Find`
  closes everything and returns `ctx.Err()` if the context ends before all
  candidates are probed.
