package log

import (
	"context"
	"log/slog"
	"os"
	"runtime"
	"time"
)

type Logger interface {
	Log(level Level, msg string, attrs ...any)
	Debug(msg string, ctx ...interface{})
	Info(msg string, ctx ...interface{})
	Warn(msg string, ctx ...interface{})
	Error(msg string, ctx ...interface{})
	Crit(msg string, ctx ...interface{})
	Handler() slog.Handler
	Enabled(ctx context.Context, level Level) bool
	With(ctx ...interface{}) Logger
	WithGroup(name string) Logger
	New(ctx ...interface{}) Logger
}

type logger struct {
	logger *slog.Logger
}

func NewLogger(h slog.Handler) Logger {
	return &logger{
		slog.New(h),
	}
}

// log records the call site skip frames above its own caller.
//
// Every exported entry point has to pass its own depth. A single constant
// cannot serve both paths: logger.Info reaches user code one frame sooner
// than the package-level log.Info, which goes through the wrapper in root.go.
// The old fixed skip of 5 was calibrated for the package path, so callers
// holding a Logger value were attributed to whatever ran above them — a test
// was reported as testing/testing.go:1934. The source location is the field
// log aggregators correlate on, so a wrong one is worse than none.
func (l *logger) log(skip int, level Level, msg string, attrs ...any) {
	if !l.Enabled(context.Background(), level) {
		return
	}
	var pcs [1]uintptr
	// +2 clears runtime.Callers itself and this frame.
	runtime.Callers(skip+2, pcs[:])
	rec := slog.NewRecord(time.Now(), level.Level(), msg, pcs[0])
	rec.Add(attrs...)
	_ = l.logger.Handler().Handle(context.Background(), rec)
}

func (l *logger) Log(level Level, msg string, attrs ...any) {
	l.log(1, level, msg, attrs...)
}

func (l *logger) Debug(msg string, ctx ...interface{}) {
	l.log(1, LevelDebug, msg, ctx...)
}

func (l *logger) Info(msg string, ctx ...interface{}) {
	l.log(1, LevelInfo, msg, ctx...)
}

func (l *logger) Warn(msg string, ctx ...any) {
	l.log(1, LevelWarn, msg, ctx...)
}

func (l *logger) Error(msg string, ctx ...interface{}) {
	l.log(1, LevelError, msg, ctx...)
}

func (l *logger) Crit(msg string, ctx ...interface{}) {
	l.log(1, LevelCrit, msg, ctx...)
	os.Exit(1)
}

func (l *logger) Handler() slog.Handler {
	return l.logger.Handler()
}

func (l *logger) Enabled(ctx context.Context, level Level) bool {
	return l.logger.Enabled(ctx, level.Level())
}

func (l *logger) With(ctx ...interface{}) Logger {
	return &logger{l.logger.With(ctx...)}
}

func (l *logger) WithGroup(name string) Logger {
	return &logger{l.logger.WithGroup(name)}
}

func (l *logger) New(ctx ...interface{}) Logger {
	return l.With(ctx...)
}
