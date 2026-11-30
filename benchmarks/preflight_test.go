package benchmarks

// Preflight assertions for the comparison benchmarks. These run outside every
// timed loop and prove the claims the comparison depends on: each library's
// enabled configuration actually serializes to the shared sink and the output
// is valid for the library's claimed format, while the disabled configurations
// write nothing. A library that fails these is misconfigured, not fast.

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

// captureWriter records everything written so preflight can inspect the exact
// bytes each library's benchmark configuration produces.
type captureWriter struct {
	buf    bytes.Buffer
	writes int
}

func (w *captureWriter) Write(p []byte) (int, error) {
	w.writes++
	return w.buf.Write(p)
}

// TestPreflight_EnabledOutputDeliveredAndValid exercises the exact Setup
// configuration of BenchmarkLibraries for each library with a single enabled
// call, then checks delivery and format.
func TestPreflight_EnabledOutputDeliveredAndValid(t *testing.T) {
	for _, lib := range libraries {
		lib := lib
		t.Run(lib.Name, func(t *testing.T) {
			capture := &captureWriter{}
			logger := lib.Setup(capture)

			lib.Info(logger)

			if capture.writes == 0 {
				t.Fatalf("%s: sink Write was never invoked on the enabled path", lib.Name)
			}
			if capture.buf.Len() == 0 {
				t.Fatalf("%s: sink received zero bytes on the enabled path", lib.Name)
			}

			out := capture.buf.String()
			switch lib.Format {
			case "json":
				if !json.Valid([]byte(out)) {
					t.Errorf("%s: claimed JSON format but output does not parse; got %q", lib.Name, out)
				}
				if !strings.Contains(out, "request completed") {
					t.Errorf("%s: JSON output does not contain the message; got %q", lib.Name, out)
				}
			case "text":
				if !strings.Contains(out, "request completed") {
					t.Errorf("%s: text output does not contain the message; got %q", lib.Name, out)
				}
			default:
				t.Errorf("%s: library declares no Format for preflight validation", lib.Name)
			}
		})
	}
}

// Every structured logger must emit the same application payload and a real
// timestamp. The standard handler uses its native time/msg metadata keys.
func TestPreflight_JSONFixtures(t *testing.T) {
	for _, lib := range libraries {
		if lib.Format != "json" {
			continue
		}
		t.Run(lib.Name, func(t *testing.T) {
			for _, fixture := range []struct {
				name  string
				emit  func(any)
				setup func(io.Writer) any
				want  map[string]any
			}{
				{"inline", lib.InfoWithFields, lib.Setup, map[string]any{"method": "GET", "status": 200.0, "latency": 0.042}},
				{"attrs", lib.LogAttrs, lib.Setup, map[string]any{"method": "GET", "status": 200.0, "latency": 0.042}},
				{"child", lib.InfoAccumulated, lib.AccumulatedCtx, map[string]any{"k1": "v1", "k2": "v2", "k3": "v3", "k4": "v4", "k5": "v5", "k6": 6.0, "k7": 7.0, "k8": true, "k9": 9.9, "k10": "v10"}},
			} {
				if fixture.emit == nil {
					continue
				}
				t.Run(fixture.name, func(t *testing.T) {
					capture := &captureWriter{}
					fixture.emit(fixture.setup(capture))
					var got map[string]any
					if err := json.Unmarshal(capture.buf.Bytes(), &got); err != nil {
						t.Fatal(err)
					}
					if capture.writes != 1 || len(got) != len(fixture.want)+3 {
						t.Fatalf("writes %d, record %v", capture.writes, got)
					}
					timeKey, msgKey := "timestamp", "message"
					if lib.Name == "slog" {
						timeKey, msgKey = "time", "msg"
					}
					stamp, _ := got[timeKey].(string)
					if _, err := time.Parse(time.RFC3339Nano, stamp); err != nil {
						t.Fatalf("timestamp %q: %v", stamp, err)
					}
					wantMsg := "request completed"
					if fixture.name == "child" {
						wantMsg = "accumulated context"
					}
					if level, _ := got["level"].(string); !strings.EqualFold(level, "info") || got[msgKey] != wantMsg {
						t.Fatalf("metadata: %v", got)
					}
					for k, v := range fixture.want {
						if got[k] != v {
							t.Errorf("%s = %v, want %v", k, got[k], v)
						}
					}
				})
			}
		})
	}
}

// TestPreflight_DisabledWritesNothing exercises the exact Setup configuration
// of BenchmarkDisabledLevel and proves the benchmark workload (and the stronger
// Info-at-Error-level case) produces zero output.
func TestPreflight_DisabledWritesNothing(t *testing.T) {
	for _, lib := range disabledLibraries {
		lib := lib
		t.Run(lib.Name, func(t *testing.T) {
			capture := &captureWriter{}
			logger := lib.Setup(capture)

			lib.InfoDisabled(logger)

			if capture.writes != 0 || capture.buf.Len() != 0 {
				t.Fatalf("%s: disabled path wrote to the sink: %d bytes, %d writes",
					lib.Name, capture.buf.Len(), capture.writes)
			}
		})
	}
}

// Compile-time guard that the sink satisfies io.Writer.
var _ io.Writer = (*benchSink)(nil)
