# Lifecycle and Concurrency

Every `Client`, datatype (`Counter`, `Variable`, `Map`, `List`), and `LocalConnectivity` owns a native
handle. Call `Close` deterministically; the runtime cleanup registered by each
constructor is only a leak fallback and is not guaranteed to run, including at process
exit.

## Client registration

`NewClient` creates a client identity. Call `client.Open()` to register it with the
backend before creating or subscribing to a datatype. Datatype construction before
registration returns `ErrCodeClientNotOpen`. If registration fails, retry `Open` on
the same client to retain its identity. After success, repeated calls reuse the
registration. Each client sharing a connectivity backend opens separately.

## Ownership and Close Order

- A datatype keeps its owning `Client` reachable until the datatype is closed.
- Closing a `Client` shuts down its worker runtime. Existing datatypes remain safe to
  inspect and close, but they can no longer synchronize.
- A client built from a `LocalConnectivity` keeps its own native reference. Closing the
  Go connectivity wrapper does not invalidate those clients.
- `Close` is idempotent, but it must not run concurrently with another method on the
  same object.

For normal application shutdown, close datatypes before clients and close the shared
connectivity after its clients:

```go
counter.Close()
variable.Close()
client.Close()
connectivity.Close()
```

When observability is enabled, the full order is:

```text
datatype.Close -> Client.Close -> LocalConnectivity.Close
               -> ShutdownObservability -> application telemetry shutdown
```

## Unsubscribe vs Close

These do different things and neither substitutes for the other. `Close` only releases
this process's native handle; it never tells anything else that the datatype is no
longer wanted. `Unsubscribe` is the opposite: it records local intent to detach and,
once a following `Sync` (or the next automatic one, with a realtime backend) carries
that intent through, moves the datatype toward `StateDisabled` — but the Go handle
itself still needs its own `Close` afterward. Call `Unsubscribe` to stop participating
in a datatype while keeping the process running; call `Close` (always, eventually) to
free the handle regardless of whether you ever unsubscribed. See
[Datatype State](https://github.com/qortoo/qortoo-rs/blob/main/docs/datatype-state.md)
in `qortoo-rs` for the state machine `Unsubscribe` drives.

## Initial State and Automatic Synchronization

Creation and subscription select an initial lifecycle state. With a realtime
backend, automatic synchronization can advance that state before the constructor
returns. The SDK-default no-op backend also acknowledges operations automatically,
so a newly created counter may already be in `StateSubscribed` when inspected.

To inspect pre-sync states deterministically, create a `LocalConnectivity`, call
`SetRealtime(false)` before constructing the client and datatypes, and pass it with
`WithLocalConnectivity`. Use explicit `Sync` calls to drive synchronization.

## Callback Concurrency

`Handler.OnStateChange` and `Handler.OnError` run asynchronously on Qortoo-owned Rust
worker threads. A handler may be entered concurrently, so its captured state must be
synchronized. It should also return promptly: blocking a handler delays later
notifications, `Client.Close`, and observability shutdown.

When a write exceeds the push buffer capacity, it returns
`ErrCodePushBufferExceededMaxMemSize` and restores the value from before the write.
`Handler.OnError` also receives the error asynchronously; applications must handle
the returned error without waiting for that callback. See
[Transactions and Rollback](https://github.com/qortoo/qortoo-rs/blob/main/docs/transaction-and-rollback.md)
for the transaction failure contract.

```go
var mu sync.Mutex
states := make([]qortoo.DatatypeState, 0, 4)

handler := &qortoo.Handler{
    OnStateChange: func(_, next qortoo.DatatypeState) {
        mu.Lock()
        states = append(states, next)
        mu.Unlock()
    },
}
```

Register a build-time handler through `DatatypeOptions` when it must observe the first
automatic synchronization. `SetHandler` replaces the handler at the same priority;
`UnsetHandler` removes it. Handler userdata is released exactly once when Rust drops the
registration, including failed registration paths.

## Error Reporting

`*qortoo.Error` exposes a numeric `Code` and the original `Msg`. Its `Error()` output
uses `qortoo: [E<code>] <message>`, preserving a matching identifier already supplied
by the native SDK. Use `errors.Is(err, &qortoo.Error{Code: qortoo.ErrCodeNotWritable})`
or inspect `Code` for decisions; message wording is informational.

## Context and Cancellation

`SyncContext(ctx)` carries `ctx`'s trace span across the FFI boundary, so the Rust
push/pull it drives — and any handler callback that push/pull goes on to dispatch —
shows up as a child of that span rather than of an unrelated background task. That is
the only thing `ctx` does here: `Sync` and `SyncContext` are both blocking calls, and
neither honours `ctx`'s cancellation or deadline. A canceled or expired `ctx` does not
interrupt an in-flight sync; the call still runs to completion (or its own error) before
returning. Plan blocking-call timeouts accordingly — a `context.WithTimeout` around
`SyncContext` will not actually bound how long the call can take.

## Transactions

The function passed to `Transaction` or `TransactionContext` runs inline on the calling
goroutine. Its `tx` datatype handle is borrowed from Rust and is valid only for the
duration of that function. Do not retain it, pass it to another goroutine, or call
`Close` on it. Returning an error or panicking rolls back every operation performed
through `tx`; a Go panic is recovered before it can unwind across the FFI boundary.

Rolling back restores the state each operation replaced, not an approximation of it: an
aborted `Variable` transaction leaves the value and the timestamp the variable held
before the transaction started, however many `Set` calls it made.

Apart from concurrent `Close` on the same object, public operations are safe for
concurrent use. Application-level ordering still matters: a callback is asynchronous,
while a transaction body is synchronous.
