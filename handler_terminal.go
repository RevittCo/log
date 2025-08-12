package log

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"runtime"
	"strconv"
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

type TerminalHandler struct {
	mu     sync.Mutex
	writer io.Writer
	level  Level
	buf    []byte
}

func NewTerminalHandler(writer io.Writer, level Level) *TerminalHandler {
	return &TerminalHandler{
		writer: writer,
		level:  level,
		buf:    make([]byte, 0, 1024),
	}
}

func (h *TerminalHandler) format(buf []byte, r slog.Record) []byte {
	b := bytes.NewBuffer(buf)

	var levelColour = ""
	switch r.Level {
	case LevelCrit.Level():
		levelColour = TerminalColourCrit
	case slog.LevelError.Level():
		levelColour = TerminalColourError
	case slog.LevelWarn.Level():
		levelColour = TerminalColourWarn
	case slog.LevelInfo.Level():
		levelColour = TerminalColourInfo
	case slog.LevelDebug.Level():
		levelColour = TerminalColourDebug
	default:
		levelColour = TerminalColourDebug
	}

	b.WriteString(levelColour)
	b.WriteString(LevelFromSlog(r.Level).TerminalString())
	b.WriteString(TerminalColourReset)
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
	b.WriteString(r.Message)

	r.Attrs(func(a slog.Attr) bool {
		if len(a.Key) > 0 {
			b.WriteString(" ")
			b.WriteString(TerminalColourKey)
			b.WriteString(a.Key)
			b.WriteString(TerminalColourReset)
			b.WriteString("=")
		}
		switch a.Value.Kind() {
		case slog.KindString:
			b.WriteString(a.Value.String())
		case slog.KindBool:
			if a.Value.Bool() {
				b.WriteString("true")
			} else {
				b.WriteString("false")
			}
		case slog.KindInt64:
			b.WriteString(strconv.FormatInt(a.Value.Int64(), 10))
		case slog.KindUint64:
			b.WriteString(strconv.FormatUint(a.Value.Uint64(), 10))
		case slog.KindFloat64:
			b.WriteString(strconv.FormatFloat(a.Value.Float64(), 'f', -1, 64))
		case slog.KindDuration:
			b.WriteString(a.Value.Duration().String())
		case slog.KindTime:
			b.WriteString(a.Value.Time().Format(TerminalTimeFormat))
		case slog.KindAny:
			b.WriteString(fmt.Sprintf("%s", a.Value))
		default:
			b.WriteString(a.Value.String())
		}
		return true
	})

	b.WriteByte('\n')

	return b.Bytes()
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
	h.mu.Lock()
	defer h.mu.Unlock()
	buf := h.format(h.buf, r)
	_, err := h.writer.Write(buf)
	if err != nil {
		return err
	}
	h.buf = buf[:0]
	return err
}

func (h *TerminalHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return h
}

func (h *TerminalHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= h.level.Level()
}

func (h *TerminalHandler) WithGroup(name string) slog.Handler {
	return h
}
