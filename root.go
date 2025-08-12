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

func Debug(msg string, ctx ...interface{}) {
	Root().Debug(msg, ctx...)
}

func Info(msg string, ctx ...interface{}) {
	Root().Info(msg, ctx...)
}

func Warn(msg string, ctx ...interface{}) {
	Root().Warn(msg, ctx...)
}

func Error(msg string, ctx ...interface{}) {
	Root().Error(msg, ctx...)
}

func Crit(msg string, ctx ...interface{}) {
	Root().Crit(msg, ctx...)
	os.Exit(1)
}
