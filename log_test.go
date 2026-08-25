package log

import (
	"bytes"
	"log/slog"
	"regexp"
	"strings"
	"testing"
)

var callerRe = regexp.MustCompile(`\] (\S+\.go:\d+) `)

func callerOf(t *testing.T, line string) string {
	t.Helper()
	m := callerRe.FindStringSubmatch(line)
	if m == nil {
		t.Fatalf("no caller in %q", line)
	}
	return m[1]
}

// Both entry points must name the line that called them. The source location
// is what a log aggregator correlates on, so attributing a record to the
// test runner or to root.go is worse than omitting it.
func TestCallerAttribution(t *testing.T) {
	var direct, pkg bytes.Buffer

	NewLogger(NewTerminalHandler(&direct, LevelDebug)).Info("via method")

	original := Root()
	SetDefault(NewLogger(NewTerminalHandler(&pkg, LevelDebug)))
	Info("via package")
	SetDefault(original)

	for _, tt := range []struct{ name, line string }{
		{"logger method", direct.String()},
		{"package function", pkg.String()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := callerOf(t, tt.line)
			if !strings.HasPrefix(got, "log/log_test.go:") {
				t.Errorf("caller = %q, want this test file", got)
			}
		})
	}
}

func TestLogMethodCallerAttribution(t *testing.T) {
	var out bytes.Buffer
	NewLogger(NewTerminalHandler(&out, LevelDebug)).Log(LevelWarn, "via Log")

	if got := callerOf(t, out.String()); !strings.HasPrefix(got, "log/log_test.go:") {
		t.Errorf("caller = %q, want this test file", got)
	}
}

func TestLevelsAreDroppedBelowThreshold(t *testing.T) {
	var out bytes.Buffer
	l := NewLogger(NewTerminalHandler(&out, LevelWarn))
	l.Debug("dropped")
	l.Info("dropped")
	l.Warn("kept")

	if strings.Contains(out.String(), "dropped") {
		t.Errorf("below-threshold record emitted: %q", out.String())
	}
	if !strings.Contains(out.String(), "kept") {
		t.Errorf("warn record missing: %q", out.String())
	}
}

// NewMultiHandler(nil) and WithAttrs over a nil member both used to seed a
// nil into the slice, which panicked on the next record.
func TestMultiHandlerToleratesNilMembers(t *testing.T) {
	var out bytes.Buffer
	h := NewMultiHandler(nil, NewTerminalHandler(&out, LevelDebug), nil)

	NewLogger(h.WithAttrs([]slog.Attr{slog.String("k", "v")})).Info("m")
	NewLogger(h.WithGroup("g")).Info("m2", "k2", "v2")

	if !strings.Contains(out.String(), "k=v") {
		t.Errorf("attrs missing: %q", out.String())
	}
	if !strings.Contains(out.String(), "g.k2=v2") {
		t.Errorf("group missing: %q", out.String())
	}
}

func TestMultiHandlerFansOut(t *testing.T) {
	var a, b bytes.Buffer
	NewLogger(NewMultiHandler(
		NewTerminalHandler(&a, LevelDebug),
		NewTerminalHandler(&b, LevelDebug),
	)).Info("both", "reason", "email already exists")

	for i, buf := range []*bytes.Buffer{&a, &b} {
		if !strings.Contains(buf.String(), `reason="email already exists"`) {
			t.Errorf("handler %d: %q", i, buf.String())
		}
	}
}
