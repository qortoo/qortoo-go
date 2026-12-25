# Getting Started

`qortoo-go` wraps the `qortoo-ffi` static library with cgo. The Go module and the
native SDK are versioned together during the pre-1.0 period, so build this module
against the exact `qortoo-rs` revision pinned in `.github/workflows/ci.yml`.

## Requirements

- Go 1.25 or newer
- `CGO_ENABLED=1` and a C toolchain
- A matching native SDK with the ABI 1.5 List entry points and un-suffixed Variable and Map functions, containing `include/qortoo.h`, `lib/libqortoo_ffi.a`,
  `lib/pkgconfig/qortoo-ffi.pc`, and `manifest.json`

The supported CI targets are Linux and macOS on the architectures provided by
`ubuntu-latest` and `macos-latest`. The native library is linked statically, so built
programs do not need `LD_LIBRARY_PATH`, `DYLD_LIBRARY_PATH`, or a separately installed
Qortoo dynamic library at runtime.

## Prepare the Native SDK

There is no published native SDK release yet. Build one from a `qortoo-rs` checkout, at
the revision this module is actually tested against:

```shell
git -C /path/to/qortoo-rs checkout "$(grep -o 'QORTOO_RS_REF: [0-9a-f]*' .github/workflows/ci.yml | cut -d' ' -f2)"
make -C /path/to/qortoo-rs native-sdk-stage
export CGO_CFLAGS="-I/path/to/qortoo-rs/target/native-sdk/debug/include"
export CGO_LDFLAGS="-L/path/to/qortoo-rs/target/native-sdk/debug/lib"
```

The repositories do not need to be siblings. For development, `make test` stages the SDK
automatically from whatever revision the `qortoo-rs` checkout is currently on — it does
not check out `QORTOO_RS_REF` for you; set `QORTOO_RS_DIR` when that checkout is
elsewhere:

```shell
QORTOO_RS_DIR=/path/to/qortoo-rs make test
```

If an SDK is already installed, derive the flags from its pkg-config metadata:

```shell
export PKG_CONFIG_PATH="/path/to/native-sdk/lib/pkgconfig"
export CGO_CFLAGS="$(pkg-config --cflags qortoo-ffi)"
export CGO_LDFLAGS="$(pkg-config --libs qortoo-ffi)"
make test
```

At process startup, the package compares the linked library's ABI major with the ABI
major in `version.go`. A mismatch panics before the application can cross an unsafe ABI
boundary. The SDK version, ABI version, target, and build profile are also recorded in
the SDK's `manifest.json`.

Use the native SDK built from the exact Rust revision in `QORTOO_RS_REF`. Before the first stable release, a symbol rename can leave the ABI version unchanged. For example, only builds of ABI 1.4 that export `qortoo_datatype_destroy` support `Destroy()`. With an older header or static library, the build can fail before the startup check runs.

## Upstream Compatibility Checks

After **Build and Test** succeeds for a push to `qortoo-rs/main`, the Rust
repository requests **Canary (qortoo-rs main)** without a SHA. Failed, canceled,
and PR builds do not request it. Changes excluded by the Rust build workflow's
path filters also do not request a canary.

At startup, Canary resolves Rust `main` once. A manual `qortoo_rs_sha` input can
select a full SHA instead; an empty input uses current main. The selected commit
can be newer than the Rust build that requested the run. The canary independently
builds the native SDK, checks ABI compatibility, and runs Go tests on Linux and
macOS against that single fixed SHA.

After both pass, the workflow proposes that exact SHA as the native SDK pin.
It does not substitute a newer SHA after testing. A comparison with Rust main
prevents pinning commits outside main's history, and comparisons with Go main's
pin and the pending automation pin prevent backward updates. Documentation or
code changes arriving during tests do not invalidate the completed check.

To retry, run Canary on this repository's `main` branch, optionally setting
`qortoo_rs_sha`. There is no daily schedule. The receiver accepts both requests
without inputs and optional SHA requests, so it can be delivered before the caller.

## Create and Update a Counter

```go
package main

import (
    "fmt"
    "log"

    "github.com/qortoo/qortoo-go"
)

func main() {
    client, err := qortoo.NewClient("my-collection", "my-client")
    if err != nil {
        log.Fatal(err)
    }
    defer client.Close()
    if err := client.Open(); err != nil {
        log.Fatal(err)
    }

    counter, err := client.SubscribeOrCreateCounter("visits", nil)
    if err != nil {
        log.Fatal(err)
    }
    defer counter.Close()

    value, err := counter.IncreaseBy(1)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(value)
}
```

This is [`examples/counter`](../examples/counter/main.go) verbatim — run it with
`go run ./examples/counter` (after preparing the native SDK above). It's also what CI's
"Compile examples" step builds on every change, so an API change that breaks this
walkthrough fails CI instead of going unnoticed.

## Store a JSON Value in a Variable

A `Variable` holds a single JSON value and resolves concurrent writes by
last-writer-wins, so every replica converges on the same winner regardless of the order
in which the writes arrive.

```go
variable, err := client.SubscribeOrCreateVariable("profile", nil)
if err != nil {
    log.Fatal(err)
}
defer variable.Close()

type Profile struct {
    Name string `json:"name"`
    Age  int    `json:"age"`
}

// Set returns the value held just before the call — JSON null before the first Set.
previous, err := variable.Set(Profile{Name: "ada", Age: 36})
if err != nil {
    log.Fatal(err)
}
fmt.Println(previous)

var profile Profile
current, err := variable.Get()
if err != nil {
    log.Fatal(err)
}
if err := current.Decode(&profile); err != nil {
    log.Fatal(err)
}
```

This fragment continues the `client` from the Counter section above; [`examples/variable`](../examples/variable/main.go)
is the same walkthrough as its own standalone, runnable program (`go run
./examples/variable`), built by CI the same way `examples/counter` is.

### JSON inputs and results

Variable, Map and List encode ordinary inputs with `encoding/json`. A Go string stores a JSON string and a byte slice stores a base64 string. To store the number 123, pass `qortoo.JSON("123")`. A direct `qortoo.JSON` input preserves the exact bytes of one valid JSON value. An encoding or validation error leaves the datatype unchanged.

Reads and edits that return a value give you a `qortoo.Value`. Its zero value represents JSON null. Use `String()` for JSON text, `Bytes()` for a copy or `Decode(&dst)` for a Go value. Numbers decoded into `any` use `json.Number`. A decoding error does not undo a completed write. Return the error from a transaction callback to roll back its edits. Pass a Value directly to another write to reuse its JSON without decoding it.

## Edit a List

```go
items, err := client.SubscribeOrCreateList("items", nil)
if err != nil {
    log.Fatal(err)
}
defer items.Close()

if err := items.InsertMany(0, []any{"a", qortoo.JSON(" 1.00 "), nil}); err != nil {
    log.Fatal(err)
}
prior, err := items.Update(1, 2)
if err != nil {
    log.Fatal(err)
}
fmt.Println(prior.String()) // " 1.00 " with its original whitespace
```

Positions start at zero. Insert before a position or append at `Len()`. `GetMany(pos, count)`, `UpdateMany(pos, values)` and `DeleteMany(pos, count)` return values in list order. Batch writes apply as one operation. Empty batches and out-of-range positions fail. Use `Delete(pos)` for one element and `Destroy()` for the entire List.

## Local synchronization

Without a connectivity option, `NewClient` uses the no-op backend. For local
synchronization, share one `LocalConnectivity` between clients:

```go
connectivity := qortoo.NewLocalConnectivity()
defer connectivity.Close()

first, err := qortoo.NewClient("my-collection", "first",
    qortoo.WithLocalConnectivity(connectivity))
if err != nil {
    log.Fatal(err)
}
defer first.Close()
if err := first.Open(); err != nil {
    log.Fatal(err)
}
```

See [Lifecycle and Concurrency](lifecycle-and-concurrency.md) before using native
handles or callbacks in a long-running service.

## Read the Current Value as JSON

Counter, Variable, Map and List each provide `ToJSON() (json.RawMessage, error)`.
Use it to read the current local value without synchronizing:

```go
raw, err := counter.ToJSON()
if err != nil {
    log.Fatal(err)
}
fmt.Println(string(raw))
```

A new Counter returns `0`, a new Variable returns `null`, a new Map returns `{}` and a new List returns `[]`. A Map includes all live entries, including entries whose value
is JSON null. Deleted entries are omitted. The SDK serializes the value as
JSON, so original formatting and object key order may differ. This method
requires the `qortoo_datatype_to_json` symbol introduced in native ABI 1.3.

## Destroy a Datatype

Call `Destroy()` on a writable, subscribed Counter, Variable, Map or List to schedule deletion of the entire datatype. Use `Unsubscribe()` to end only this client's subscription or `Map.Remove()` to remove a single entry.

With manual connectivity, call `Sync()` on the same handle to confirm the request.

```go
if err := counter.Destroy(); err != nil {
    log.Fatal(err)
}
if err := counter.Sync(); err != nil {
    log.Fatal(err)
}
```

Realtime connectivity sends the request automatically. If synchronization fails transiently and the handle remains in `StateDestroying`, retry `Sync()` on that handle. Confirmation changes the state to `StateDisabled` and discards unacknowledged edits from the send buffer. Release the handle with `Close()` as usual.
