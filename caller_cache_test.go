package velocity

import (
	"bytes"
	"encoding/json"
	"runtime"
	"strings"
	"testing"
)

// legacyCaptureCaller is captureCaller as it was before the PC cache:
// runtime.Caller for file and line, FuncForPC for the function.
func (l *Logger) legacyCaptureCaller(entry *Entry, extraSkip int) {
	skip := 4 + l.cfg.CallerSkip + extraSkip
	pc, file, line, ok := runtime.Caller(skip)
	if !ok {
		return
	}
	shortFile := file
	for i := len(file) - 1; i >= 0; i-- {
		if file[i] == '/' || file[i] == '\\' {
			shortFile = file[i+1:]
			break
		}
	}
	entry.Caller = shortFile
	entry.Line = line
	if fn := runtime.FuncForPC(pc); fn != nil {
		entry.Function = fn.Name()
	}
}

// The helpers below reproduce the real frame layout (captureCaller, logInternal,
// log, Info) so the cached and legacy implementations are measured from the same
// depth at the same call site.

//go:noinline
func probeInternal(l *Logger, e *Entry, legacy bool) {
	if legacy {
		l.legacyCaptureCaller(e, 0)
		return
	}
	l.captureCaller(e, 0)
}

//go:noinline
func probeLog(l *Logger, e *Entry, legacy bool) { probeInternal(l, e, legacy) }

//go:noinline
func probeInfo(l *Logger, e *Entry, legacy bool) { probeLog(l, e, legacy) }

// inlinedUser is small enough to be inlined into its caller, which is the case
// where a physical frame holds several logical ones.
func inlinedUser(l *Logger, e *Entry, legacy bool) { probeInfo(l, e, legacy) }

func callerTestLogger(buf *bytes.Buffer) *Logger {
	cfg := defaultConfig()
	cfg.ConsoleOutput = nil
	cfg.StructuredOutput = buf
	cfg.StructuredLevel = LevelDebug
	cfg.AddCaller = true
	return newFromConfig(cfg)
}

// The cached capture must report exactly what runtime.Caller plus FuncForPC
// reported, including for a call site that is itself inlined into its caller.
func TestCaptureCaller_MatchesRuntimeCaller(t *testing.T) {
	t.Parallel()
	l := callerTestLogger(&bytes.Buffer{})

	sites := map[string]func(l *Logger, e *Entry, legacy bool){
		"direct":   func(l *Logger, e *Entry, legacy bool) { probeInfo(l, e, legacy) },
		"inlined":  func(l *Logger, e *Entry, legacy bool) { inlinedUser(l, e, legacy) },
		"closure":  func(l *Logger, e *Entry, legacy bool) { func() { probeInfo(l, e, legacy) }() },
		"deferred": func(l *Logger, e *Entry, legacy bool) { defer probeInfo(l, e, legacy) },
	}
	for name, site := range sites {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// Two passes: the second is served from the cache.
			for pass := range 2 {
				want, got := GetEntry(), GetEntry()
				site(l, want, true)
				site(l, got, false)
				if want.Caller == "" || want.Line == 0 || want.Function == "" {
					t.Fatalf("reference capture empty: %+v", want)
				}
				if got.Caller != want.Caller || got.Line != want.Line || got.Function != want.Function {
					t.Errorf("pass %d: cached %s:%d %s, runtime.Caller %s:%d %s",
						pass, got.Caller, got.Line, got.Function, want.Caller, want.Line, want.Function)
				}
				want.Release()
				got.Release()
			}
		})
	}
}

type callerRecord struct {
	Caller string `json:"caller"`
	Line   int    `json:"line"`
}

// Every public entry point that captures a caller must report its own call
// site, for the logger and for children made by With, Detailed and friends.
func TestCaptureCaller_EveryEntryPointReportsCallSite(t *testing.T) {
	t.Parallel()

	type call struct {
		do   func(l *Logger)
		name string
	}
	// Each do records its own line and issues the call
	// on that same line, so the expected line is exact.
	var wantLine int
	mark := func() {
		_, _, line, _ := runtime.Caller(1)
		wantLine = line
	}
	calls := []call{
		{name: "Debug", do: func(l *Logger) { mark(); l.Debug("m") }},
		{name: "Info", do: func(l *Logger) { mark(); l.Info("m") }},
		{name: "Warn", do: func(l *Logger) { mark(); l.Warn("m") }},
		{name: "Error", do: func(l *Logger) { mark(); l.Error("m") }},
		{name: "Fatal", do: func(l *Logger) { mark(); l.Fatal("m") }},
		{name: "Status", do: func(l *Logger) { mark(); l.Status(LevelInfo, StatusOK, "m") }},
		{name: "Group", do: func(l *Logger) { mark(); l.Group(LevelInfo, "m", GroupItem{Text: "i"}) }},
		{name: "Continue", do: func(l *Logger) { mark(); l.Continue(LevelInfo, "m", "l1") }},
		{name: "With", do: func(l *Logger) { mark(); l.With(String("a", "b")).Info("m") }},
		{name: "Detailed", do: func(l *Logger) { mark(); l.Detailed().Info("m") }},
		{name: "WithComponent", do: func(l *Logger) { mark(); l.WithComponent("c").Warn("m") }},
		{name: "WithRequest", do: func(l *Logger) { mark(); l.WithRequest("r").Error("m") }},
	}
	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			// Serial: wantLine is shared across the table.
			var buf bytes.Buffer
			cfg := defaultConfig()
			cfg.ConsoleOutput = nil
			cfg.StructuredOutput = &buf
			cfg.StructuredLevel = LevelDebug
			cfg.AddCaller = true
			cfg.FatalHandler = func() {}
			l := newFromConfig(cfg)

			for pass := range 3 { // later passes hit the cache
				buf.Reset()
				c.do(l)
				var rec callerRecord
				line := strings.SplitN(buf.String(), "\n", 2)[0]
				if err := json.Unmarshal([]byte(line), &rec); err != nil {
					t.Fatalf("pass %d: bad JSON %q: %v", pass, line, err)
				}
				if rec.Caller != "caller_cache_test.go" || rec.Line != wantLine {
					t.Errorf("pass %d: got %s:%d, want caller_cache_test.go:%d",
						pass, rec.Caller, rec.Line, wantLine)
				}
			}
		})
	}
}

// CallerSkip must still shift the reported frame by the configured amount.
func TestCaptureCaller_HonoursCallerSkip(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	cfg := defaultConfig()
	cfg.ConsoleOutput = nil
	cfg.StructuredOutput = &buf
	cfg.StructuredLevel = LevelDebug
	cfg.AddCaller = true
	cfg.CallerSkip = 1
	l := newFromConfig(cfg)

	wrapper := func() { l.Info("m") }
	_, _, wrapLine, _ := runtime.Caller(0)
	wrapper() // line wrapLine+1 is the wrapper call; CallerSkip=1 reports it
	var rec callerRecord
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &rec); err != nil {
		t.Fatalf("bad JSON %q: %v", buf.String(), err)
	}
	if rec.Line != wrapLine+1 {
		t.Errorf("CallerSkip=1 reported line %d, want %d", rec.Line, wrapLine+1)
	}
}
