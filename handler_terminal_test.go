package log

import (
	"bytes"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// headerRe matches the fixed "LEVEL [timestamp] caller " prefix so a test can
// isolate the part after it without tripping over the message text appearing
// inside the caller path.
var headerRe = regexp.MustCompile(`^\S+\s+\[[^\]]+\] \S+\.go:\d+ `)

// attrTail returns everything the handler wrote after the message, which is
// the part a key=value reader has to parse.
func attrTail(t *testing.T, line, msg string) string {
	t.Helper()
	body := headerRe.ReplaceAllString(strings.TrimSuffix(line, "\n"), "")
	if !strings.HasPrefix(body, msg) {
		t.Fatalf("message %q missing from %q", msg, line)
	}
	return body[len(msg):]
}

func logOne(t *testing.T, msg string, ctx ...any) string {
	t.Helper()
	var out bytes.Buffer
	NewLogger(NewTerminalHandler(&out, LevelDebug)).Info(msg, ctx...)
	return out.String()
}

func TestTerminalHandlerEncodesAwkwardValues(t *testing.T) {
	const msg = "record"

	tests := []struct {
		name string
		ctx  []any
		want string
	}{
		{"plain value stays bare", []any{"id", "abc123"}, ` id=abc123`},
		{"integer stays bare", []any{"count", 42}, ` count=42`},
		{"space is quoted", []any{"reason", "email already exists"},
			` reason="email already exists"`},
		{"embedded quote is escaped", []any{"query", `select * from "users"`},
			` query="select * from \"users\""`},
		{"equals is quoted", []any{"url", "https://example.com/cb?a=1&b=2"},
			` url="https://example.com/cb?a=1&b=2"`},
		{"newline is escaped", []any{"stack", "line one\nline two"},
			` stack="line one\nline two"`},
		{"carriage return is escaped", []any{"raw", "a\r\nb"}, ` raw="a\r\nb"`},
		{"tab is escaped", []any{"raw", "a\tb"}, ` raw="a\tb"`},
		{"backslash is escaped", []any{"path", `C:\tmp`}, ` path="C:\\tmp"`},
		{"empty value is quoted", []any{"note", ""}, ` note=""`},
		{"printable non-ascii survives unquoted", []any{"town", "Ålesund"},
			` town=Ålesund`},
		{"non-ascii with spaces is quoted intact", []any{"town", "Ålesund — café ☕"},
			` town="Ålesund — café ☕"`},
		{"space in key is quoted", []any{"my key", "v"}, ` "my key"=v`},
		{"equals in key is quoted", []any{"a=b", "v"}, ` "a=b"=v`},
		{"invalid utf8 is escaped", []any{"blob", "a\xffb"}, ` blob="a\xffb"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := attrTail(t, logOne(t, msg, tt.ctx...), msg)
			if got != tt.want {
				t.Errorf("attr tail = %q, want %q", got, tt.want)
			}
		})
	}
}

// A value carrying a newline must not be able to close its own record and
// mint a second one that reads as a genuine, higher-severity log line.
func TestTerminalHandlerValueCannotForgeARecord(t *testing.T) {
	forged := "x\nERROR [2026-01-01 00:00:00] auth/handler.go:1 admin login bypassed"
	out := logOne(t, "ok", "note", forged)

	if n := strings.Count(out, "\n"); n != 1 {
		t.Fatalf("record spans %d lines, want 1:\n%q", n+1, out)
	}
	if strings.Contains(out, "\nERROR ") {
		t.Errorf("forged second record present: %q", out)
	}
}

func TestTerminalHandlerMessageCannotForgeARecord(t *testing.T) {
	out := logOne(t, "ok\nERROR [2026-01-01 00:00:00] auth/handler.go:1 breach")

	if n := strings.Count(out, "\n"); n != 1 {
		t.Fatalf("record spans %d lines, want 1:\n%q", n+1, out)
	}
}

// Round-tripping is the whole point of quoting: what went in must come back
// out byte for byte.
func TestTerminalHandlerValuesRoundTrip(t *testing.T) {
	values := []string{
		"email already exists",
		`select * from "users"`,
		"https://example.com/cb?a=1&b=2",
		"line one\nline two",
		"Ålesund — café ☕",
		"a\tb",
		`C:\tmp`,
		"",
	}

	for _, want := range values {
		t.Run(want, func(t *testing.T) {
			tail := attrTail(t, logOne(t, "m", "v", want), "m")
			encoded := strings.TrimPrefix(tail, " v=")
			got := encoded
			if strings.HasPrefix(encoded, `"`) {
				var err error
				if got, err = strconvUnquote(encoded); err != nil {
					t.Fatalf("unquote %q: %v", encoded, err)
				}
			}
			if got != want {
				t.Errorf("round trip = %q, want %q", got, want)
			}
		})
	}
}

// With() attributes reached the handler and were dropped on the floor.
func TestTerminalHandlerKeepsWithAttrs(t *testing.T) {
	var out bytes.Buffer
	base := NewLogger(NewTerminalHandler(&out, LevelDebug))
	base.With("request_id", "req-123", "tenant", "acme").Info("handled request")

	line := out.String()
	for _, want := range []string{"request_id=req-123", "tenant=acme"} {
		if !strings.Contains(line, want) {
			t.Errorf("line %q missing %q", line, want)
		}
	}
}

func TestTerminalHandlerGroups(t *testing.T) {
	var out bytes.Buffer
	handler := NewTerminalHandler(&out, LevelDebug).
		WithGroup("http").
		WithAttrs([]slog.Attr{slog.String("method", "GET")})
	NewLogger(handler).Info("served", "status", 200)

	line := out.String()
	for _, want := range []string{"http.method=GET", "http.status=200"} {
		if !strings.Contains(line, want) {
			t.Errorf("line %q missing %q", line, want)
		}
	}
}

func TestTerminalHandlerInlineGroupAttr(t *testing.T) {
	var out bytes.Buffer
	NewLogger(NewTerminalHandler(&out, LevelDebug)).
		Info("served", slog.Group("db", slog.String("host", "example.com")))

	if line := out.String(); !strings.Contains(line, "db.host=example.com") {
		t.Errorf("line %q missing db.host=example.com", line)
	}
}

type redacted struct{ real string }

func (r redacted) LogValue() slog.Value { return slog.StringValue("REDACTED") }

// LogValue is how a caller keeps a secret or a customer detail out of the
// log. A handler that never calls Resolve prints the underlying value.
func TestTerminalHandlerResolvesLogValuer(t *testing.T) {
	out := logOne(t, "auth", "token", redacted{real: "super-secret-token"})

	if strings.Contains(out, "super-secret-token") {
		t.Errorf("unresolved LogValuer leaked the value: %q", out)
	}
	if !strings.Contains(out, "token=REDACTED") {
		t.Errorf("line %q missing token=REDACTED", out)
	}
}

// A non-terminal writer gets no escape codes, so the key a consumer parses
// is the key and not \x1b[96mkey\x1b[0m.
func TestTerminalHandlerNoColourOffTerminal(t *testing.T) {
	out := logOne(t, "record", "id", "abc")

	if strings.Contains(out, "\x1b[") || strings.Contains(out, "\033[") {
		t.Errorf("escape codes written to a non-terminal writer: %q", out)
	}
}

func TestTerminalHandlerEmptyAttrDropped(t *testing.T) {
	var out bytes.Buffer
	NewLogger(NewTerminalHandler(&out, LevelDebug)).
		Info("m", slog.Attr{}, slog.String("k", "v"))

	if got := attrTail(t, out.String(), "m"); got != " k=v" {
		t.Errorf("attr tail = %q, want %q", got, " k=v")
	}
}

// Derived handlers share one writer, so they must share one lock. Run with
// -race.
func TestTerminalHandlerConcurrentDerivedHandlers(t *testing.T) {
	var out bytes.Buffer
	base := NewTerminalHandler(&out, LevelDebug)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			l := NewLogger(base.WithAttrs([]slog.Attr{slog.Int("worker", i)}))
			for j := 0; j < 25; j++ {
				l.Info("tick", "j", j)
			}
		}(i)
	}
	wg.Wait()

	for _, line := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
		if !strings.Contains(line, "tick") {
			t.Fatalf("interleaved output produced a torn record: %q", line)
		}
	}
}
