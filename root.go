package log

import (
	"log/slog"
	"os"
	"sync"
)

var (
	lock sync.RWMutex
	root Logger
)

func init() {
	root = NewLogger(NewTerminalHandler(os.Stdout, LevelDebug))
}

func SetDefault(l Logger) {
	lock.Lock()
	defer lock.Unlock()
	root = l
	if lg, ok := l.(*logger); ok {
		slog.SetDefault(lg.logger)
	}
}

func Root() Logger {
	lock.RLock()
	defer lock.RUnlock()

	return root
}

func New(ctx ...interface{}) Logger {
	return Root().With(ctx...)
}

// rootLog exists so the package-level helpers report their own caller rather
// than themselves. The depth of 2 covers rootLog and the exported wrapper
// above it. A Logger that did not come from NewLogger cannot be measured this
// way, so it falls back to the interface and keeps its own attribution.
func rootLog(level Level, msg string, ctx ...interface{}) {
	if l, ok := Root().(*logger); ok {
		l.log(2, level, msg, ctx...)
		return
	}
	Root().Log(level, msg, ctx...)
}

func Debug(msg string, ctx ...interface{}) {
	rootLog(LevelDebug, msg, ctx...)
}

func Info(msg string, ctx ...interface{}) {
	rootLog(LevelInfo, msg, ctx...)
}

func Warn(msg string, ctx ...interface{}) {
	rootLog(LevelWarn, msg, ctx...)
}

func Error(msg string, ctx ...interface{}) {
	rootLog(LevelError, msg, ctx...)
}

func Crit(msg string, ctx ...interface{}) {
	rootLog(LevelCrit, msg, ctx...)
	os.Exit(1)
}
