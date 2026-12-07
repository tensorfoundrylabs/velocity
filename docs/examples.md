# Examples

Every example lives in [`examples/`](../examples/) and runs from the repo root
with `go run ./examples/<name>`, or `make -C examples run-<name>`. The
screenshots are real output from those programs.

## Basic

Levels, typed fields, child loggers and a nested field tree.

```bash
go run ./examples/basic
```

![basic](../assets/screenshots/basic.png)

## Terminal velocity

The kitchen sink: a fake GPU cluster deployment using banners, trees, tables,
status badges, continuation blocks, secure fields and a ring buffer.

```bash
go run ./examples/terminal-velocity
```

![terminal velocity](../assets/screenshots/hero.png)

## Status items

`Logger.Status` prints a badge under the current log line. JSON writers get a
normal record with a `status` field.

```bash
go run ./examples/status-items
```

![status items](../assets/screenshots/status.png)

## Groups

`Logger.Group` prints a counted, indented list, such as registered routes or
config checks.

```bash
go run ./examples/groups
```

![groups](../assets/screenshots/groups.png)

## Continuation blocks

`Logger.Continue` attaches extra lines to one log record, so a startup banner
or an error with hints stays together.

```bash
go run ./examples/continuation
```

![continuation](../assets/screenshots/continuation.png)

## Component logging

With `WithComponentStyling()`, a component name, counts, timings and state
changes are shown inline. JSON output keeps every field as is.

```bash
go run ./examples/component-logging
```

![component logging](../assets/screenshots/components.png)

## Tables

`NewTable` and `log.Table` size columns to their content.

```bash
go run ./examples/tables
```

![tables](../assets/screenshots/tables.png)

## Pretty output

Banners, sections, boxes, key-value lists, bullets and trees through the
`Pretty` helper.

```bash
go run ./examples/pretty-output
```

![pretty output](../assets/screenshots/pretty.png)

## Themes

The built-in themes are Night Owl, Solarized, Dracula, Nord and Mono. These
are three of them.

```bash
go run ./examples/themes
```

![themes](../assets/screenshots/themes.png)

To make your own, see [`examples/custom-theme`](../examples/custom-theme/).

## Secure fields

`Secure`, `SecureURL`, `Redacted` and `Truncated` fields, plus `<secure>` tags
in messages. This run is piped, so it isn't a trusted terminal and the values
are redacted.

```bash
go run ./examples/secure
```

![secure fields](../assets/screenshots/secure.png)

## Console and JSON together

One logger writing coloured lines for people and JSON for a log pipeline, with
caller info.

```bash
go run ./examples/json-logging
```

![json logging](../assets/screenshots/json.png)

## slog

Using Velocity as the `log/slog` handler, with groups and context fields.

```bash
go run ./examples/slog-bridge
```

![slog bridge](../assets/screenshots/slog.png)

## Progress and spinners

Progress bars and spinners from `velocity/live`. In a terminal they animate.
This capture was piped, so each widget printed one summary line instead.

```bash
go run ./examples/progress
```

![progress](../assets/screenshots/progress.png)

## Others

| Example | What it shows |
|---|---|
| [async-output](../examples/async-output/) | `WithAsyncOutput` in block and drop modes, with drop counts |
| [cli](../examples/cli/) | CSV on stdout with progress on stderr, and JSON diagnostics with `-ci` |
| [custom-theme](../examples/custom-theme/) | `NewTheme` with your own colours and style slots |
| [hyperlinks](../examples/hyperlinks/) | OSC 8 terminal links and their fallbacks |
| [multi-writer](../examples/multi-writer/) | `AddWriter`, `FilteredWriter`, `WriterFunc`, trusted writers |
| [notify](../examples/notify/) | `Notify`, `NotifyLines` and `NotifyBox` for operator messages that skip the log pipeline |
| [ring-buffer](../examples/ring-buffer/) | `RingBufferWriter` with `Snapshot` and `Subscribe` |
| [sampling](../examples/sampling/) | `CountSampler` for cutting down noisy logs |
