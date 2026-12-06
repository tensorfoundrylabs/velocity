<p align="center">
  <img src="assets/banner.png" alt="Velocity" width="600" /><br/>
  <a href="https://github.com/tensorfoundrylabs/velocity/actions/workflows/ci.yml"><img src="https://github.com/tensorfoundrylabs/velocity/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://pkg.go.dev/github.com/tensorfoundrylabs/velocity/v2"><img src="https://pkg.go.dev/badge/github.com/tensorfoundrylabs/velocity/v2.svg" alt="Go Reference"></a>
  <a href="https://goreportcard.com/report/github.com/tensorfoundrylabs/velocity"><img src="https://goreportcard.com/badge/github.com/tensorfoundrylabs/velocity" alt="Go Report Card"></a>
  <a href="https://github.com/tensorfoundrylabs/velocity/releases/latest"><img src="https://img.shields.io/github/v/release/tensorfoundrylabs/velocity?color=blue" alt="Release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/tensorfoundrylabs/velocity" alt="License"></a>
  <a href="https://github.com/tensorfoundrylabs/velocity"><img src="https://img.shields.io/github/go-mod/go-version/tensorfoundrylabs/velocity" alt="Go Version"></a>
</p>

Velocity is a structured logger for Go. It writes readable, coloured output
to a terminal and plain JSON to everything else, and it doesn't allocate on
the hot path. We use it in our applications such as
[FoundryOS](https://tensorfoundry.io/products/foundryos) and [Alloy](https://tensorfoundry.io/products/alloy).

<p align="center">
  <img src="assets/screenshots/hero.png" alt="Velocity console output: log lines with fields, a continuation block, debug lines, a table and status badges" />
</p>

## Install

```bash
go get github.com/tensorfoundrylabs/velocity/v2
```

Go 1.24 or newer. Two dependencies: `golang.org/x/term` and `github.com/rivo/uniseg`.

## Quick start

```go
log := velocity.New(velocity.WithDevelopment())
defer log.Close()

log.Info("server started", velocity.String("addr", ":8080"), velocity.Int("workers", 4))

req := log.With(velocity.String("request_id", "req-abc-123"))
req.Warn("rate limit approaching", velocity.Int("remaining", 5))
```

![basic example output](assets/screenshots/basic.png)

Pick a preset for where the program runs:

```go
velocity.New(velocity.WithDevelopment())   // coloured console, debug level
velocity.New(velocity.WithProduction())    // JSON to stderr, info level
velocity.New(velocity.WithContainer())     // JSON to stdout, info level
velocity.New(velocity.WithTesting(t))      // writes through t.Log
velocity.New(velocity.WithNop())           // discards everything
```

## What's in it

- Typed fields (`String`, `Int`, `Float64`, `Bool`, `Duration`, `Error`, `Any`, ...) that log without allocating.
- Console output for people and JSON for machines, from the same call.
- Tables, boxes, trees, banners, status badges, grouped lists and multi-line blocks.
- Spinners and progress bars in `velocity/live` that don't fight with log lines.
- `Secure` fields and `<secure>` tags, redacted on anything that isn't a trusted terminal.
- Five built-in themes and custom ones.
- A `log/slog` handler in `velocity/slogbridge`.
- Optional async JSON output with batching, sampling, a ring buffer for in-process capture, and counters for dropped records and failed writes.

## Status, groups and blocks

```go
log.Status(velocity.LevelInfo, velocity.StatusOK, "postgres connected",
    velocity.String("host", "db.internal"), velocity.Duration("latency", 4*time.Millisecond))

log.Group(velocity.LevelInfo, "Registering translator routes",
    velocity.GroupItem{Text: "GET  /translate"},
    velocity.GroupItem{Text: "POST /translate"},
)

log.Continue(velocity.LevelInfo, "HTTP server listening",
    "Available at: http://localhost:8080",
    "Metrics:      http://localhost:9090/metrics",
)
```

![status items](assets/screenshots/status.png)

## Tables

```go
log.Table([]string{"Service", "Status", "Latency"}, [][]string{
    {"auth-api", "HEALTHY", "12ms"},
    {"search", "DEGRADED", "380ms"},
})
```

![tables](assets/screenshots/tables.png)

## Secrets

`Secure` values print in full only on a trusted terminal. Pipes, files and
JSON writers get `[REDACTED]` unless you mark the writer trusted.

```go
log.Info("user authenticated", velocity.Secure("session_token", token))
log.Info("connecting to <secure>redis://admin:hunter2@cache.internal</secure>")
```

![secure fields](assets/screenshots/secure.png)

## JSON

```go
log := velocity.New(
    velocity.WithConsoleOutput(os.Stdout),
    velocity.WithStructuredOutput(file),
)
```

![console and json output](assets/screenshots/json.png)

For high-volume services, `WithAsyncOutput` moves the JSON write off the
calling goroutine and can batch records into fewer writes:

```go
log := velocity.New(
    velocity.WithProduction(),
    velocity.WithAsyncOutput(velocity.AsyncConfig{
        Queue:  256,
        OnFull: velocity.AsyncBlock, // or AsyncDrop to never block
        Batch:  velocity.AsyncBatchConfig{MaxRecords: 32, MaxBytes: 8192},
    }),
)
defer log.Close() // drains the queue
```

Put `WithAsyncOutput` after any preset, since a preset resets the config.
`log.StructuredDroppedCount()` and `log.WriteErrorCounts()` tell you what didn't
make it.

## slog

```go
vlog := velocity.New(velocity.WithDevelopment())
slog.SetDefault(slogbridge.NewLogger(vlog))

slog.Info("request handled", "method", "GET", "status", 200)
```

`WithContextFields` pulls fields such as request IDs out of a `context.Context`:

```go
handler := slogbridge.NewHandler(vlog).WithContextFields(func(ctx context.Context, sink slogbridge.FieldSink) {
    if id, ok := ctx.Value(requestIDKey{}).(string); ok {
        sink.Add(velocity.String("request_id", id))
    }
})
```

## Progress and spinners

Give the logger and the widgets the same `live.Output` and log lines won't
land in the middle of a spinner:

```go
out := live.NewOutput(os.Stderr)
log := velocity.New(velocity.WithConsoleOutput(out))
spin := live.NewSpinner(out, "working")

log.Info("logged while the spinner runs")
spin.Stop()
```

When stderr isn't a terminal, widgets print one summary line instead of
redrawing.

## Colour

Colour is on when stdout is a terminal. `NO_COLOR=1` turns it off and
`FORCE_COLOR=1` turns it on (handy in Windows terminals that report a pipe).
`NO_COLOR` wins if both are set. `FORCE_COLOR` only changes colour: secure
fields stay redacted on a pipe.

## Shutdown

Call `Close` before exiting. It waits for in-flight writes and drains async
output, and it's shared by a logger and all its children. It never closes an
`io.Writer` you passed in. `Fatal` writes everything queued before it, then
exits; slog records at fatal level are logged but don't exit.

## More

- [Examples with screenshots](docs/examples.md), and the runnable code in [examples/](examples/)
- [API reference](https://pkg.go.dev/github.com/tensorfoundrylabs/velocity/v2)
- [Changelog](CHANGELOG.md)

## Licence

[MIT](LICENSE)
