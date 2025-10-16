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

func (l *logger) Log(level Level, msg string, attrs ...any) {
	if !l.Enabled(context.Background(), level) {
		return
	}
	callerPC := func(skip int) uintptr {
		var pcs [1]uintptr
		runtime.Callers(skip, pcs[:])
		return pcs[0]
	}
	rec := slog.NewRecord(time.Now(), level.Level(), msg, callerPC(5))
	rec.Add(attrs...)
	_ = l.logger.Handler().Handle(context.Background(), rec)
}

func (l *logger) Debug(msg string, ctx ...interface{}) {
	l.Log(LevelDebug, msg, ctx...)
}

func (l *logger) Info(msg string, ctx ...interface{}) {
	l.Log(LevelInfo, msg, ctx...)
}

func (l *logger) Warn(msg string, ctx ...any) {
	l.Log(LevelWarn, msg, ctx...)
}

func (l *logger) Error(msg string, ctx ...interface{}) {
	l.Log(LevelError, msg, ctx...)
}

func (l *logger) Crit(msg string, ctx ...interface{}) {
	l.Log(LevelCrit, msg, ctx...)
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
