<p align="center">
  <img src="assets/banner.png" alt="Velocity" width="600" /><br/>
  <a href="https://github.com/tensorfoundrylabs/velocity/actions/workflows/ci.yml"><img src="https://github.com/tensorfoundrylabs/velocity/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://pkg.go.dev/github.com/tensorfoundrylabs/velocity/v2"><img src="https://pkg.go.dev/badge/github.com/tensorfoundrylabs/velocity/v2.svg" alt="Go Reference"></a>
  <a href="https://goreportcard.com/report/github.com/tensorfoundrylabs/velocity"><img src="https://goreportcard.com/badge/github.com/tensorfoundrylabs/velocity" alt="Go Report Card"></a>
  <a href="https://github.com/tensorfoundrylabs/velocity/releases/latest"><img src="https://img.shields.io/github/v/release/tensorfoundrylabs/velocity?color=blue" alt="Release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/tensorfoundrylabs/velocity" alt="License"></a>
  <a href="https://github.com/tensorfoundrylabs/velocity"><img src="https://img.shields.io/github/go-mod/go-version/tensorfoundrylabs/velocity" alt="Go Version"></a>
</p>

Fast, allocation-optimised structured logging for Go with rich terminal output. Battle-tested in TensorFoundry's [FoundryOS](https://tensorfoundry.io/products/foundryos) where it powers all CLI logging.

## Install

```bash
go get github.com/tensorfoundrylabs/velocity/v2
```

## Quick Start

```go
log := velocity.New(velocity.WithDevelopment())
log.Info("server started", velocity.String("addr", ":8080"), velocity.Int("workers", 4))
```

To see one command produce terminal progress, CI diagnostics and a pipeable CSV result, run the [inventory CLI example](#cli-output-for-terminals-and-ci).

## Packages

```go
import (
    "github.com/tensorfoundrylabs/velocity/v2"           // core logging, writers, renderables, themes
    "github.com/tensorfoundrylabs/velocity/v2/live"      // spinners and progress bars
    "github.com/tensorfoundrylabs/velocity/v2/slogbridge" // log/slog bridge
)
```

| Package | Description |
|---------|-------------|
| `velocity` | Core logger, typed fields, console/JSON/multi/ring-buffer writers, themes, renderables (Box, Table, Tree, Banner, …), secure-field redaction, Hyperlink helper |
| `velocity/live` | Stateful animated types: `ProgressBar`, `Spinner`, `MultiProgress` |
| `velocity/slogbridge` | `Handler` implementing `log/slog.Handler` (package name: `slogbridge`) |

## Features

- **Allocation-free scalar JSON logging** — inline string, integer, boolean, duration and float fields can be logged without a heap allocation. A child created with `With` caches the JSON encoding of its leading immutable scalar fields for the primary JSON writer once it logs repeatedly.
- **Cheap disabled path** — filtering a call with an inline string or numeric field allocates nothing.
- **Options-only construction** — single `New(opts ...Option)` with preset options: `WithDevelopment()`, `WithProduction()`, `WithContainer()`, `WithTesting(t)`, `WithNop()`
- **Immutable themes** — `NewTheme` with `ThemeOption`, semantic `StyleSlot` enum, `Theme.Format(slot, s)` for coloured output without raw ANSI, five built-in themes
- **Renderables in root** — `Box`, `Table`, `Tree`, `Banner`, `KeyValue`, `SystemInfo` all live in the root package; `log.Table(...)`, `log.Box(...)` etc. are convenience methods
- **Field-level redaction** — `Secure`, `SecureURL`, `Redacted`, `Truncated` constructors; `<secure>...</secure>` tag scanning; per-writer trust model via `WriterTrusted()`
- **StatusItem / Group / ContinuationBlock** — structured visual primitives for check-lists, count-headed route lists, and multi-line server startup output
- **OSC 8 hyperlinks** — `Hyperlink(uri, text)` with TTY detection, three fallback modes, composes with `Theme.Format`
- **Notify channel** — `Logger.Notify/NotifyLines/NotifyBox` for ephemeral operator output that bypasses the structured pipeline
- **Ring buffer writer** — `RingBufferWriter` with `Snapshot(n)` and `Subscribe(ctx, bufSize)` for in-process log capture
- **slog bridge** — `slogbridge.NewHandler` implements `log/slog.Handler` for incremental adoption
- **Log sampling**: `CountSampler` is consulted before any entry or pool work, so sampled-out calls stop after the level check; `Logger.Fatal` is exempt and always delivered
- **Component-aware pretty output** — opt-in `WithComponentStyling()` folds service name, count, timing, and state-transition fields into compact inline indicators on the console; JSON output is unaffected and keeps every field expanded
- **Nil-safe and testable** — every public method handles nil receivers; overridable `FatalHandler`; `WithTesting(t)` preset

## Performance

The November comparison measures synchronous JSON delivery to a counting writer,
including inline fields, reused child loggers and child creation. It also
measures allocations, caller latency, queue loss and throughput on an OS pipe.
Every structured comparison writes a timestamp and the same application fields.
The report includes the before/after measurements, peer libraries and commands
for reproducing each workload. [November benchmark results](benchmarks/november.md)

### Pretty rendering (September 2026 baseline)

| Renderable | ASCII ns/op | Unicode ns/op |
|------------|------------:|--------------:|
| Table | 738.0 | 3272.5 |
| Box | 308.8 | 1103.5 |
| Banner | 231.4 | 610.8 |

Tables, boxes, banners and component columns are measured in terminal cells
(grapheme clusters via [uniseg](https://github.com/rivo/uniseg)), so Unicode
output aligns correctly at the cost of the wider measurement. ASCII output
(the common case) takes an allocation-free fast path and never touches uniseg.

Snapshot copies are deliberate allocation costs, not regressions: `String()`
results that must survive pooling copy their bytes (48 B, 1 alloc), and each
ring-buffer subscriber receives a cloned field snapshot it owns (91 B, 3
allocs). A 64-entry `Snapshot(n)` deep copy costs 10240 B / 65 allocs because
the caller owns the result.

## Usage

### Presets

```go
log := velocity.New(velocity.WithDevelopment())   // coloured console, debug level
log := velocity.New(velocity.WithProduction())    // JSON to stderr, info level
log := velocity.New(velocity.WithContainer())     // JSON to stdout, info level
log := velocity.New(velocity.WithTesting(t))      // writes via t.Log, cleaned up on test exit
log := velocity.New(velocity.WithNop())           // discards all output
```

### Typed fields

```go
log.Info("request handled",
    velocity.String("method", "GET"),
    velocity.Int("status", 200),
    velocity.Float64("duration_ms", 12.4),
    velocity.Bool("cached", true),
    velocity.Duration("elapsed", 42*time.Millisecond),
    velocity.Error("err", err),
)
```

### Child loggers

```go
reqLog := log.With(velocity.String("request_id", "req-abc123"))
reqLog.Info("handling request")

compLog := log.WithComponent("scheduler")
compLog.Debug("job queued", velocity.Int("job_id", 7))
```

### Secure fields and redaction

```go
// Plaintext on TTY console, [REDACTED] in JSON and non-TTY output.
log.Info("user authenticated", velocity.Secure("token", "tok_abc123"))

// <secure> tag scanning works in message strings too.
log.Info("connecting to <secure>redis://admin:hunter2@cache.internal</secure>")
```

### Themes

```go
// Built-in themes.
log := velocity.New(velocity.WithTheme(velocity.ThemeNightOwl))

// Custom theme with semantic slots.
theme := velocity.NewTheme("Custom",
    velocity.WithLevelColours(debug, info, warn, err, fatal),
    velocity.WithStyleSlot(velocity.SlotGood, velocity.RGB(0x00, 0xFF, 0xAA)),
)
styled := theme.Format(velocity.SlotGood, "all systems go")
```

**Colour model.** Colour is automatically enabled when stdout is a real terminal (via `term.IsTerminal`). Two environment variables override detection:

| Variable | Effect |
|---|---|
| `NO_COLOR=1` | Always disable ANSI, regardless of terminal type |
| `FORCE_COLOR=1` | Always enable ANSI, regardless of terminal type |

`NO_COLOR` takes precedence over `FORCE_COLOR`. `FORCE_COLOR=1` is useful on Windows where terminal emulators such as VS Code, Windows Terminal, and Git Bash proxy stdout through a named pipe, which causes `term.IsTerminal` to return false even in a fully colour-capable terminal.

`FORCE_COLOR` changes presentation only. It does not make a pipe, file, or
buffer a trusted terminal: secure fields remain redacted there. `WithBufferSize`
and `WithFieldPoolSize` remain accepted for v2 compatibility but no longer tune
the shared pools.

### Renderables

```go
// Convenience methods route through the console writer mutex.
log.Table([]string{"Service", "Status"}, [][]string{{"api", "running"}})
log.Box("Deploy Complete", "3/4 nodes healthy")

// Standalone construction for embedding or capture.
t := velocity.NewTable(headers, rows, velocity.ThemeNightOwl)
fmt.Print(t.String())
```

### Visual primitives

```go
// StatusItem: themed badge with level-aware routing.
log.Status(velocity.LevelInfo, velocity.StatusOK, "postgres connected",
    velocity.Duration("latency", 4*time.Millisecond))

// Group: count-headed indented list.
log.Group(velocity.LevelInfo, "Registered routes",
    velocity.GroupItem{Text: "GET  /api/users"},
    velocity.GroupItem{Text: "POST /api/orders"},
)

// ContinuationBlock: multi-line output anchored to one structured entry.
log.Continue(velocity.LevelInfo, "Server listening",
    "API:     "+velocity.Hyperlink("http://localhost:8080", "http://localhost:8080"),
    "Metrics: "+velocity.Hyperlink("http://localhost:9090/metrics", "http://localhost:9090/metrics"),
)
```

### log/slog bridge

```go
import "github.com/tensorfoundrylabs/velocity/v2/slogbridge"

vlog := velocity.New(velocity.WithDevelopment())
slog.SetDefault(slogbridge.NewLogger(vlog))

slog.Info("request handled", "method", "GET", "status", 200)
```

Use `WithContextFields` to include IDs already carried in a request context.
The bridge adds those fields after attributes set with `With` and before
attributes on the log call. Context fields keep their top-level keys when
`WithGroup` qualifies the slog attributes. The extractor adds fields to a
`slogbridge.FieldSink`, which is only valid during the call: there is no slice
to keep, a one-field extractor allocates nothing per record on an entry with
spare capacity (an entry already holding 64 fields grows its storage and can
allocate per record), and a sink kept past the call is an inert no-op. `sink.Add(f)` adds one field and
`sink.AddAll(fs...)` adds several (copying `fs`, so a shared slice is safe). Repeated `WithContextFields` calls compose and run in
order; passing `nil` changes nothing. A nil context is treated as `context.Background()`.

```go
type requestIDKey struct{}

handler := slogbridge.NewHandler(vlog).WithContextFields(func(ctx context.Context, sink slogbridge.FieldSink) {
    if id, ok := ctx.Value(requestIDKey{}).(string); ok {
        sink.Add(velocity.String("request_id", id))
    }
})

ctx := context.WithValue(context.Background(), requestIDKey{}, "req-123")
log := slog.New(handler).WithGroup("http")
log.LogAttrs(ctx, slog.LevelInfo, "request handled", slog.Int("status", 200))
```

This emits `request_id="req-123"` alongside `http.status=200`. See the
[runnable slog bridge example](examples/slog-bridge/).

## Lifecycle and shutdown

Parent and child loggers share one writer family and one lifetime. Once any
`Close` completes, the whole family is closed for good: subsequent log calls
are dropped, `AddWriter` cannot revive output, and concurrent `Close` calls
all wait for the same drain and return the same recorded result (worker close
errors are joined with `errors.Join`). Close also waits for calls that were
already admitted: every console and JSON write registers as in-flight for its
whole formatting cycle, so a paused call completes or is dropped rather than
writing after Close returned. `Logger.Close` never closes an
`io.Writer` you supplied; whoever constructed it still owns it.

`Logger.Fatal` is exempt from sampling and never takes the queue-full drop
path: it waits for preceding accepted entries, its own write, and a flush
before invoking the `FatalHandler` (or exiting). A custom handler that returns
leaves the logger reusable. Ordinary `io.Writer`s cannot be cancelled, so a
stalled destination can block `Fatal` and `Close` indefinitely: delivery is
not faked with a timeout. Records arriving through `log/slog` or
`Logger.LogEntry` at the fatal level are logged like any other entry and never
exit the process; only `Logger.Fatal` has process-control semantics.

### Batched JSON output

For a pipe or file that accepts newline-delimited JSON, the async writer can
combine queued records into a single write. It sends a lone record immediately.
The record and byte limits bound each batch. A larger individual record is
written on its own.

```go
log := velocity.New(
    velocity.WithProduction(),
    velocity.WithStructuredOutput(dst),
    velocity.WithAsyncOutput(velocity.AsyncConfig{
        Queue:  256,
        OnFull: velocity.AsyncBlock,
        Batch:  velocity.AsyncBatchConfig{MaxRecords: 32, MaxBytes: 8192},
    }),
)
```

`Batch` lives in `AsyncConfig`, so batching cannot be set without async output
or lost to the wrong option order. The zero value writes each record on its own.
Setting either bound enables batching and the other defaults (64 records,
32 KiB); `MaxRecords: 1` also disables it. `WithAsyncOutput` must still follow
any preset option (`WithProduction` and friends), because a preset applied after
it resets the whole config, including the async settings. `MaxRecords` is capped at 4096 and `MaxBytes` at 1 MiB; negative or larger
values are an error from `TryNew`, and `New` panics with a string containing its
text.

Use `AsyncBlock` when every accepted record must reach a healthy sink.
`AsyncDrop` lets producers continue when the queue is full.
`log.StructuredDroppedCount()` reports queue losses. `log.WriteErrorCounts()`
reports failures on the console, structured output and named writers. A failed
batch counts as one failed write, so read `StructuredLost` for the number of
records that failed writes did not fully deliver (a short write's whole accepted
records are not counted; a partly accepted one is). Check the error from `log.Close()` after
draining asynchronous output.

### Sharing a terminal with live widgets

```go
out := live.NewOutput(os.Stdout)
log := velocity.New(velocity.WithConsoleOutput(out))
spin := live.NewSpinner(out, "working")

log.Info("logged while the spinner is running") // clears, writes, redraws
spin.Stop()
```

Pass the same `*live.Output` to `WithConsoleOutput` and every widget
constructor. Log records then clear the active live rows, write the whole
record, and redraw the live area in one serialised operation, so lines never
glue themselves onto spinner frames. Ordinary `io.Writer` constructors keep
working standalone: they just don't coordinate, and raw writes that bypass
the shared object are outside the guarantee.

## CLI output for terminals and CI

The [inventory export example](examples/cli/) writes CSV to stdout in both
modes. In the terminal, a progress bar and warnings share one `live.Output`
on stderr. When stderr is redirected, the bar emits a plain completion line.

```bash
go run ./examples/cli > inventory.csv
```

The terminal shows the warning and the completed progress bar on stderr.

```text
2026-11-28 00:24:04 [WARN] Skipping item without a SKU row: 2
Preparing inventory [████████████████████████████████████████] 100% (4/4) completed in 1s
2026-11-28 00:24:04 [INFO] Inventory export finished event: inventory_export_finished elapsed_ms: 1002 outcome: success rows: 3
```

The CSV result is ready to pipe to another command or save as an artifact.

```csv
sku,quantity
A100,12
B205,4
C301,7
```

Use `-ci` to write newline-delimited JSON diagnostics to stderr. Filter the
completion event by its stable `event` key and read its `elapsed_ms` and
`outcome` fields.

```bash
go build -o inventory-export ./examples/cli
./inventory-export -ci > inventory.csv 2> inventory.ndjson
jq -c 'select(.event == "inventory_export_finished")' inventory.ndjson
```

`inventory.ndjson` contains the warning and completion records.

```jsonl
{"timestamp":"2026-11-28T00:24:02.480547302+11:00","level":"WARN","message":"Skipping item without a SKU","row":2}
{"timestamp":"2026-11-28T00:24:02.981354724+11:00","level":"INFO","message":"Inventory export finished","event":"inventory_export_finished","elapsed_ms":1001,"outcome":"success","rows":3}
```

If writing the CSV fails with an error the writer returns, the command records
`outcome: "failure"` with the write error and exits with status 1. This does
not cover a closed downstream pipe: writing to one raises SIGPIPE, which can
terminate the process before the failure event is recorded.

## Integration

### Log rotation with lumberjack

```go
rotator := &lumberjack.Logger{Filename: "/var/log/app.log", MaxSize: 500, Compress: true}
log := velocity.New(
    velocity.WithConsoleOutput(os.Stdout),
    velocity.WithStructuredOutput(rotator),
)
```

## Dependencies

Two: [`golang.org/x/term`](https://pkg.go.dev/golang.org/x/term) for TTY detection and [`github.com/rivo/uniseg`](https://github.com/rivo/uniseg) for terminal cell widths in the pretty renderers. No other external dependencies.

## Similar Libraries

- [pTerm](https://github.com/pterm/pterm) — visually rich terminal output library; Velocity trades some visual features for speed and lower allocations
- [logrus](https://github.com/sirupsen/logrus) — popular structured logger; Velocity targets lower per-call cost for high-volume CLI workloads

## Licence

[MIT](LICENSE)
