package log

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

var _ slog.Handler = (*TerminalHandler)(nil)

const (
	TerminalColourReset = "\033[0m"
	TerminalColourError = "\x1b[31m"
	TerminalColourWarn  = "\x1b[33m"
	TerminalColourInfo  = "\x1b[32m"
	TerminalColourDebug = "\x1b[36m"
	TerminalColourCrit  = "\x1b[35m"
	TerminalColourKey   = "\033[96m"
	TerminalTimeFormat  = "2006-01-02 15:04:05"
)

// terminalOutput is the state a handler and every handler derived from it via
// WithAttrs/WithGroup must share. The mutex has to be shared rather than
// copied: derived handlers write to the same io.Writer, and two of them
// holding separate locks would interleave bytes mid-record.
type terminalOutput struct {
	mu     sync.Mutex
	writer io.Writer
	buf    []byte
}

type TerminalHandler struct {
	out    *terminalOutput
	level  Level
	colour bool
	groups []string
	pre    []byte
}

func NewTerminalHandler(writer io.Writer, level Level) *TerminalHandler {
	return &TerminalHandler{
		out: &terminalOutput{
			writer: writer,
			buf:    make([]byte, 0, 1024),
		},
		level:  level,
		colour: supportsColour(writer),
	}
}

// supportsColour reports whether writer is an interactive terminal. Escape
// codes are decoration for a human at a TTY; written to a file, a pipe or a
// container's stdout they are bytes every downstream consumer has to strip
// before it can read the key it wraps. Honours the NO_COLOR convention.
func supportsColour(writer io.Writer) bool {
	file, ok := writer.(*os.File)
	if !ok {
		return false
	}
	if _, set := os.LookupEnv("NO_COLOR"); set {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func levelColour(l slog.Level) string {
	switch l {
	case LevelCrit.Level():
		return TerminalColourCrit
	case slog.LevelError:
		return TerminalColourError
	case slog.LevelWarn:
		return TerminalColourWarn
	case slog.LevelInfo:
		return TerminalColourInfo
	default:
		return TerminalColourDebug
	}
}

func (h *TerminalHandler) format(buf []byte, r slog.Record) []byte {
	b := bytes.NewBuffer(buf)

	h.paint(b, levelColour(r.Level))
	b.WriteString(LevelFromSlog(r.Level).TerminalString())
	h.paint(b, TerminalColourReset)
	b.WriteString("[")
	b.WriteString(r.Time.Format(TerminalTimeFormat))
	b.WriteString("]")

	if pc := r.PC; pc != 0 {
		fr, _ := runtime.CallersFrames([]uintptr{pc}).Next()
		if fr.File != "" && fr.Line != 0 {
			b.WriteString(" ")
			b.WriteString(shortSource(fr.File, fr.Line))
		}
	}

	b.WriteString(" ")
	b.WriteString(EncodeMessage(r.Message))

	b.Write(h.pre)
	prefix := h.groupPrefix()
	r.Attrs(func(a slog.Attr) bool {
		h.writeAttr(b, prefix, a)
		return true
	})

	b.WriteByte('\n')

	return b.Bytes()
}

func (h *TerminalHandler) paint(b *bytes.Buffer, colour string) {
	if h.colour {
		b.WriteString(colour)
	}
}

// writeAttr appends one " key=value" pair, flattening groups onto dotted keys
// the way slog's own handlers do.
func (h *TerminalHandler) writeAttr(b *bytes.Buffer, prefix string, a slog.Attr) {
	// Resolve is the LogValuer contract: a type that hides a credential or a
	// customer detail behind LogValue only stays hidden if the handler asks.
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return
	}
	if a.Value.Kind() == slog.KindGroup {
		attrs := a.Value.Group()
		if len(attrs) == 0 {
			return
		}
		if a.Key != "" {
			prefix += a.Key + "."
		}
		for _, sub := range attrs {
			h.writeAttr(b, prefix, sub)
		}
		return
	}

	b.WriteString(" ")
	if a.Key != "" {
		h.paint(b, TerminalColourKey)
		b.WriteString(EncodeKey(prefix + a.Key))
		h.paint(b, TerminalColourReset)
		b.WriteString("=")
	}
	b.WriteString(EncodeAttrValue(a.Value))
}

func shortSource(file string, line int) string {
	dir := filepath.Base(filepath.Dir(file))
	base := filepath.Base(file)
	if dir == "." || dir == "/" || dir == base {
		return base + ":" + strconv.Itoa(line)
	}
	return dir + "/" + base + ":" + strconv.Itoa(line)
}

func (h *TerminalHandler) Handle(ctx context.Context, r slog.Record) error {
	h.out.mu.Lock()
	defer h.out.mu.Unlock()
	buf := h.format(h.out.buf, r)
	_, err := h.out.writer.Write(buf)
	// Reset even when the write failed, otherwise a writer that errors once
	// leaves the scratch buffer holding that record and the next one is
	// appended to it.
	h.out.buf = buf[:0]
	return err
}

func (h *TerminalHandler) clone() *TerminalHandler {
	return &TerminalHandler{
		out:    h.out,
		level:  h.level,
		colour: h.colour,
		groups: h.groups,
		pre:    h.pre,
	}
}

func (h *TerminalHandler) groupPrefix() string {
	if len(h.groups) == 0 {
		return ""
	}
	return strings.Join(h.groups, ".") + "."
}

// WithAttrs preformats the attributes once, at the point the groups open
// around them are known. Returning the receiver unchanged — as this did —
// silently discards every attribute a caller attaches with With().
func (h *TerminalHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	c := h.clone()
	b := bytes.NewBuffer(append([]byte(nil), h.pre...))
	prefix := h.groupPrefix()
	for _, a := range attrs {
		h.writeAttr(b, prefix, a)
	}
	c.pre = b.Bytes()
	return c
}

func (h *TerminalHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= h.level.Level()
}

func (h *TerminalHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	c := h.clone()
	c.groups = append(append([]string(nil), h.groups...), name)
	return c
}
