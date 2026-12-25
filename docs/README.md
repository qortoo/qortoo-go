# qortoo-go Documentation

This repository owns the Go API and its cgo adapter. The Rust core, C ABI, generated header, and native SDK releases are maintained in [`qortoo-rs`](https://github.com/qortoo/qortoo-rs).

| Document | Description |
| --- | --- |
| [Getting Started](getting-started.md) | Native SDK setup, build requirements, Counter and Variable examples, and List edits |
| [Lifecycle and Concurrency](lifecycle-and-concurrency.md) | `Close` vs `Unsubscribe`, cleanup fallback, callback threading, context/cancellation, and transaction lifetime |
| [Observability](observability.md) | Logging, tracing, metrics, shutdown, and W3C trace-context propagation |
| [Performance](performance.md) | Central benchmark runs and result interpretation |

A `Client` provides `Counter`, [`Variable`](https://github.com/qortoo/qortoo-rs/blob/main/docs/variable.md), [`Map`](https://github.com/qortoo/qortoo-rs/blob/main/docs/map.md), and [`List`](getting-started.md#edit-a-list).

Variable, Map and List encode ordinary Go inputs with `encoding/json`. Pass `qortoo.JSON` directly to preserve pre-encoded bytes or reuse a returned `qortoo.Value`. Call [`Value.Decode`](getting-started.md#store-a-json-value-in-a-variable) when you need a Go value.

The C ABI contract, error mapping, callback/userdata ownership, header generation, and native SDK staging are documented by [`qortoo-rs`](https://github.com/qortoo/qortoo-rs/blob/main/docs/go-binding.md).
