# Velocity

Standalone Go logging library. Zero-allocation hot path, rich terminal output, hand-rolled JSON. Module path: `github.com/tensorfoundrylabs/velocity/v2`.

## Commands

```bash
make ready              # Pre-commit gate (read-only): pinned tools, tidy, fmt, align, lint, vet, test-race
make perf-gate          # Alloc-regression gate vs docs/bench-baseline.txt (slow; pre-tag)
make test               # Run all tests
make test-race          # Tests with race detector
make test-cover         # Tests with coverage report
make lint               # golangci-lint (strict, all linters, read-only; lint-fix mutates)
make fmt                # goimports + gofumpt -extra (rewrites files; fmt-check is the gate)
make bench              # Quick bench (count=3) with allocs
make bench-baseline     # Capture count=10 run to docs/bench-baseline.txt
make install-tools      # golangci-lint, betteralign, goimports, gofumpt, benchstat
make help               # All targets
```

## Packages

Three public packages: root `velocity`, `velocity/live`, `velocity/slogbridge`, plus `internal/callsite` (PC-keyed call-site cache shared by the root and slogbridge). `live` has no root imports; `slogbridge` imports root. Direct dependencies: `golang.org/x/term` (TTY detection) and `github.com/rivo/uniseg` v0.4.7 (terminal cell widths, pretty renderers only).

### Root

| File | Purpose |
|------|---------|
| `logger.go` | `Logger`, log methods, child loggers, `writerSet` sharing |
| `entry.go` | Pooled `Entry`, atomic ref counting |
| `field.go` / `field_convert.go` | Zero-alloc typed fields via `unsafe.Pointer`; typed nil guards via `reflect` |
| `config.go` | `Config`, TTY detection, `resolveColourForWriter` (NO_COLOR/FORCE_COLOR) |
| `options.go` | `New(opts...)` functional options; `WithDevelopment`, `WithProduction`, `WithContainer`, `WithNop`, `WithHighThroughput`, `WithTheme`, `WithLevel`, `WithStructuredLevel`, etc. |
| `level.go` | Log levels, `ParseLevel`, `MustParseLevel`; level is stored as a bare `atomic.Int32` on `Logger` |
| `writer.go` | `Writer`, `WriterFunc`, `NoOpWriter`, `FilteredWriter`, capability interfaces, `WriterTrusted()` |
| `writer_console.go` | Themed ANSI console output; colour permission fixed at construction (`colourAllowed`/`colourExplicitlyDisabled`) |
| `writer_console_rb.go` | Deprecated batching console writer over the bounded byte queue; use `ConsoleWriter` |
| `writer_json.go` | Hand-rolled JSON (no `encoding/json`); `encoding/json` only on the `Any` fallback |
| `writer_json_async.go` | Opt-in async structured output: `AsyncConfig` (queue, `OnFull`, `Batch`)/`AsyncPolicy`, bounded queue, single drainer, optional batching, `DroppedCount`; Fatal rides a barrier, Close drains via stop sentinel |
| `writer_multi.go` | Async fan-out to named writers; `WriteReliable` barrier for Fatal/Close; workers close own writer, errors joined |
| `writer_ring.go` | `RingBufferWriter`, `EntrySnapshot`, `Snapshot`, `Subscribe`, `Stats` |
| `ringbuffer.go` | Bounded power-of-2 byte queue: short mutex, owned byte storage, single drainer goroutine, drop-on-full counted |
| `template.go` | Log line templates with level styles and caller |
| `theme.go` | Immutable themes via `NewTheme` + `ThemeOption`; `StyleSlot` enum; `Theme.Format`/`Wrap`/`Stylish` |
| `sampler.go` | `CountSampler` for high-volume reduction |
| `timestamp_cache.go` | `secondTimeCache`: lock-free one-second formatted-time cache for JSON headers and console timestamps |
| `context.go` | `context.Context` integration |
| `buffer.go` / `pool.go` | Tiered buffer pool, `UnsafeString`, entry/field pools |
| `errors.go` | Sentinel errors |
| `renderable.go` | `Renderable` and `TTYRenderable` interfaces; `Box`, `Table`, `Banner`, `Tree`, `KeyValue`, `SystemInfo` |
| `status.go` | `StatusItem`, `StatusKind` (`StatusOK/Fail/Warn/Info/Pending/Skipped`), `Logger.Status` (inline render) |
| `group.go` | `Group`, `GroupItem`, `Logger.Group` |
| `continuation.go` | `ContinuationBlock`, `Logger.Continue` |
| `pretty.go` | `Pretty` facade, `NewPretty`, `NewPrettyFromLogger`, `CreateBanner` |
| `secure.go` | `Secure`, `SecureURL`, `Redacted`, `Truncated` field constructors; `<secure>` tag scanner (`applySecureTags` extends it to group/continuation payloads) |
| `hyperlink.go` | OSC 8 `Hyperlink`, `HyperlinksSupported`, `HyperlinkFallback`, `WithHyperlinkFallback` |

### `velocity/live`

`output.go`: `Output` and `NewOutput(w)`, an opt-in shared terminal coordinator. Pass the SAME `*Output` to `WithConsoleOutput` and the widget constructors; it serialises clearing live rows, whole log records and redraws. Terminal/cursor capability comes from the real destination only.
`progress.go`: `ProgressBar`, `Spinner`, `MultiProgress`, `SpinnerStyle`. Exactly-once finalisation (CAS finaliser + waiter join); non-terminal output emits one summary line on Complete and no cursor escapes.

### `velocity/slogbridge`

`handler.go`: `Handler` implementing `log/slog.Handler`. `NewHandler`, `NewLogger`. `WithAttrs` pre-converts to velocity `Field`s (exactly sized: two allocations) and binds them through `Logger.With` lazily, once that handler has handled `bindAfter` (4) records, so a short-lived handler only appends its fields and a long-lived one gets the JSON prefix cache (the child is pinned at `LevelDebug`; `Handle` and `Enabled` gate on the backing logger's live level; `WithGroup`/`WithContextFields` go through `clone` and start their own count); `WithGroup` caches dotted prefix. `Handler` holds only immutable fields plus a pointer to its `bindState` (the `bound` child and `handled` count, allocated in one block with the handler, so no extra allocation), so a by-value copy is race-free and `go vet` clean as in v2.3.0; a copy shares the state, as it shares the attrs. After extractors and LogValuers run, a bound handler re-checks the backing logger's live level (the bound child is pinned at Debug), so a callback's `SetLevel` drops the record on either side of `bindAfter`. `WithContextFields(ContextFieldsFunc)` takes `func(ctx, sink FieldSink)`: `FieldSink` is a by-value handle (pooled `sinkState` with a mutex + generation) issued per extractor call and retired as that call returns, even by panic; `Add`/`AddAll` append straight to the entry's own `Fields` (0 allocs for a one-field extractor on an entry with spare capacity; the outcome is independent of pooled capacity, but an entry already holding 64 `WithAttrs` fields plus an extracted field grows its storage and allocates per record) under the mutex, and are guaranteed race-free no-ops from any goroutine once retired, so there is no slice to retain; every `*Handler` method is nil-receiver safe; repeated calls compose in order, `nil` is a no-op, a nil ctx becomes `context.Background()`. A record mapped to `LevelFatal` is logged but never exits the process; only `Logger.Fatal` has process-control semantics.

## Design

- **Caller capture**: `captureCaller` takes one PC from `runtime.Callers` into a stack buffer and resolves it through `internal/callsite`: an immutable `Info` behind an atomic pointer in a 1024-slot direct-mapped table, PC verified on read, so a collision re-resolves rather than returning another site's data. A hit allocates nothing.
- **Zero-alloc hot path**: `unsafe.Pointer` + `int64` field storage. Integer fields via `formatInt` stack buffer. Entry pooling with CAS-based return. ANSI codes pre-cached on `Theme`. Timestamps via the per-second `secondTimeCache` (below), with `time.AppendFormat` on a miss or an uncached layout. Writers format outside the mutex; lock only for I/O. The JSON writer appends to a plain `[]byte` (`jsonBuf`, seeded from a pooled `bytes.Buffer`'s spare capacity) and commits into the buffer only for the async queue or when a record outgrows it, adopting the grown storage rather than copying it.
- **Nil-safe**: every public method handles nil receivers. Typed nils caught via `reflect` in `Error`/`Stringer` constructors.
- **Thread-safe**: atomic level checks and mutex-protected writers.
- **Trust model**: writers default-untrusted. `WriterTrusted()` opt-in. `Secure` field plaintext only shown to trusted writers. `<secure>...</secure>` scanning is content-driven: the maybe-secure flag is derived from message content whenever scanning is on, independent of the current writer mix, so an `AddWriter` between scan and dispatch can never leak plaintext. Each writer then applies its own trust (redact for untrusted, strip markers for trusted). `WithSecureTags(false)` opts out of tag scanning, never of `Secure`-field redaction.
- **Colour resolution**: permission is fixed at writer construction: `WithColour(false)` survives every theme swap, and a mono-to-coloured swap restores colour only where permission allows. `NO_COLOR` disables ANSI, `FORCE_COLOR` enables styling on non-terminals but never grants trust or cursor control; trust remains based on the actual writer fd.
- **Family close**: parent and children share `writerSet` close state. After any member's `Close` completes the family is closed for good (no `AddWriter` revival); concurrent Closes all wait on the same drain and return the same recorded result. Built-in wrappers never close caller-owned `io.Writer`s; worker close errors are joined.
- **Fatal semantics**: `Logger.Fatal` is exempt from the sampler and delivered via a reliable ordered path (awaits preceding accepted entries, its own write, Flush) before `FatalHandler`/exit; a returning handler leaves the logger reusable. `LogEntry`/slog at `LevelFatal` never exits. A stalled generic `io.Writer` can block Fatal/Close indefinitely; there is no fake timeout.
- **Timestamp cache**: `secondTimeCache` (timestamp_cache.go) is a sequence-lock cache of one formatted second keyed by (unix second, `*time.Location`, layout identity) plus the location's zone (offset and abbreviation), re-read from the location on every hit so an in-place overwrite (`*loc = *time.FixedZone(..)`) is never served stale (the abbreviation is compared only for layouts that print it, so an unstorably long zone name cannot disable the cache; 0 allocs, and `BenchmarkSecondTimeCache_Hit` compares a hit with `AppendFormat`); hits and misses allocate nothing and never block. JSON uses it for `RFC3339Nano` (cached `RFC3339` plus spliced nanoseconds; the zone suffix length is read from the text, so offsets of 100h or more match stdlib); console layouts without fractional seconds cache the whole string, and any other layout (fractional seconds, or output over 64 bytes, which is formatted straight into the destination) falls back to `AppendFormat`. The record is single-slot, so each `ConsoleWriter` owns its template cache and an RFC3339 cache for status/group lines; the writer passes it into every template render, so `SetTheme` copies of the template and `SetTemplate` (which installs the given template itself, as v2.3.0 did) keep it and `nil`, `TemplateDefault` or one built template given to several writers never shares a cache; `ConsoleWriterRB` passes none and uses a shared fallback; and `With`/`Detailed` children share the writer. JSON record headers use one process-wide cache; `Time` field values are formatted directly so an arbitrary instant cannot evict the header's record.
- **Cell widths**: one three-tier `visibleLen` measures headers, cells, boxes, banners and component columns in terminal cells: allocation-free printable-ASCII fast path, then `uniseg.StringWidth`, then pooled escape-strip whole-measure for strings interleaving ESC with text. ANSI/OSC sequences are ignored; truncation never splits a grapheme cluster.
- **`Logger.Status`** renders inline (indented under parent log line, no own timestamp) on the console; JSON writers still receive structured records with `status` field.
- **Shared `writerSet`**: parent and child loggers (`With`, `Detailed`, `WithComponent`, `WithRequest`) share writer topology and `scanSecure` atomic, so `AddWriter` after child creation is visible everywhere.
- **No `encoding/json`** in hot paths.
- **Async structured output** (opt-in via `WithAsyncOutput`, which must follow any preset): the caller formats each record, a single drainer goroutine performs the write from a bounded queue (default `DefaultAsyncQueue` = 8192), so no syscall or mutex held across one runs on the logging goroutine. `AsyncBlock` (zero value) back-pressures losslessly; `AsyncDrop` never blocks and counts losses in `Logger.StructuredDroppedCount`. Fatal rides a barrier so it and everything before it are written before the `FatalHandler`; Flush/Close drain everything accepted, with no timeout. Queue memory: a queued record keeps its buffer until written, so a full queue holds `Queue` buffers; a record of up to 2 KiB is compacted into a 2 KiB pooled buffer before queueing (both modes; the 32 KiB-capacity formatting buffer goes straight back to its pool), larger records hold their formatting buffer. `Queue` x 32 KiB (256 MiB at the default depth) bounds only a queue of pool-eligible buffers: the 32 KiB cap applies on return to the pool after delivery, so records over 32 KiB wait at their own size (their backing capacity, which can exceed the record's length) and the queue holds the sum of those capacities. Console output stays synchronous; without the option behaviour is unchanged. **Batching** is `AsyncConfig.Batch` only (zero value = off; there is no separate option, so it cannot be lost to option order): the drainer combines queued records up to `MaxRecords`/`MaxBytes` and writes as soon as the queue empties. Bounds are capped at `MaxAsyncBatchRecords`/`MaxAsyncBatchBytes` and `validateConfig` rejects out-of-range values with an ordinary error (no exported sentinel; the defaults are unexported); `NewAsyncJSONWriter` clamps instead because it cannot return an error.
- **Write errors and lost records**: `ConsoleWriter`/`JSONWriter.WriteErrorCount`, `MultiWriter.WriteErrorCounts` and `Logger.WriteErrorCounts` count failed destination writes (a failed batch is one error). `JSONWriter.LostRecordCount` / `WriteErrorCounts.StructuredLost` count the records failed writes did not fully deliver (`writeOutput(p, records)`, less whole records a short write accepted; it can equal the write-error count, and exceeds it when a failed batch held several records), mirroring `RingBuffer`'s drop accounting; queue drops stay in `StructuredDroppedCount`. `StructuredLost` covers only the logger's primary JSON writer; a named async JSON writer exposes its own `LostRecordCount`, and per-named-writer lost counts in `WriteErrorCounts` are not provided.
- **`With` JSON prefix**: leading scalar `With` fields are pre-encoded for the logger's own JSON writer, never in `With` itself (`jsonPrefixCache`, one atomic pointer on the hot path). A child's first `prefixBuildAfter-1` writes do no prefix-building allocation (inherited seed as is, else uncached; a child with more than 64 base fields still grows entry storage per record) and it builds on write `prefixBuildAfter`; a parent builds when its `prefixBuildAfter`-th child is created (`noteChild`) so per-request children are seeded even if the parent never writes. Measured: eager encoding or building on the first write made create-and-write-once children slower than no cache. `writeJSONFields` assumes entry fields start with `baseFields` (Logger merges them in that order on every path); it only guards a slice shorter than the prefix, falling back to uncached output, and cannot detect mismatched leading fields.
- **Inline indicators** (opt-in, pretty-only, JSON unaffected): `WithComponentStyling()` enables compact header indicators — a hashed-colour component name + muted `│` bar, `(N)` count suffix, `⏱ …` timing suffix, and `⟳ from → to` state-transition arrows. Promoted fields are removed from the tree by default (`removeFromTree=true`). Configured via `WithComponentField`, `WithComponentColumnWidth`, `WithCountFields`, `WithTimingFields`, `WithStateTransitionPairs`, `WithInlineGlyphs`. The component palette is set via `WithComponentPalette` / `WithComponentColour` `ThemeOption`s. JSON writers are never affected.

## Concurrency

- **Level gate**: `Logger.level` is a bare `atomic.Int32`; a single atomic load per log call means sub-threshold entries never allocate. `writerSet.closing` is the write-admission gate for the whole family.
- `MultiWriter`: per-writer buffered channels (256 cap) fanned out from an insertion-ordered slice replaced under `mw.mu` on Add/Remove, non-blocking send, `Retain`/`Release` lifecycle. `WriteReliable` (Fatal/Close) blocks until workers process everything enqueued before it, then flushes in-line. Workers close their own writer via defer; close errors are joined into `Close`'s result. Lock order: `writers.mu` then `mw.mu`; external callbacks (e.g. `SetTheme`) run outside both.
- `RingBuffer`: mutex-guarded bounded power-of-2 byte queue, owned byte storage, single drainer goroutine with wake-token-or-pending plus a 10ms backstop; drop-on-full is counted, accepted order preserved, Close drains then is idempotent.
- `Entry`: `atomic.Int32` ref count; CAS to pool prevents double-release. Final release clears pointer-bearing storage (strings, logger, field values, the `Time` location) and drops oversized field slices; the reusable buffer keeps its bytes until next use.
- `themeState`: one mutex-guarded theme shared by a logger and all its children; renderers snapshot it before rendering and it is never held across writer or renderable calls.
- `Logger.Render`/`RenderRaw`/`Newline`: render into a pooled buffer outside the lock, acquire `consoleWriter.mu` only for the final write: same mutex as log calls, so rich output cannot interleave.

## Linting

`default: all` in `.golangci.yml`. `unsafe.Pointer` usage excluded from gosec G103 in field/buffer files. Run `make lint` to verify.

## Code quality

**Always**: run `make ready` before commit · Australian English · comment **why**, not what.

**Never**: add dependencies without discussion · use `encoding/json` in hot paths · use `interface{}` where typed fields exist · create `_v2`/`_new`/`.bak` files · use `fmt.Sprintf` / `strconv.Itoa` on hot paths.

## Review

Run `/review-velocity` for an Opus-powered review covering concurrency, memory, correctness, performance, API, and benchmark validation.
