<div align="center" style="padding-top: 30px; padding-bottom: 30px">
    <h1><span style="color: aqua">L</span>og</h1>
</div>

[![License][License-Image]][License-URL]
[![Release][Release-Image]][Release-URL]

[License-URL]: https://opensource.org/licenses/MIT
[License-Image]: https://img.shields.io/badge/License-MIT-yellow.svg

Log is a simple go logging package that is a wrapper aroung slog.

## Install

```bash
go get github.com/RevittCo/log
```

## Handler Interface

You can create your own handler for use with this package. Just make it implement this interface.

```go
type Handler interface {
    Enabled(ctx context.Context, l slog.Level) bool
    Handle(ctx context.Context, r slog.Record) error
    WithAttrs(attrs []slog.Attr) slog.Handler
    WithGroup(name string) slog.Handler
}
```

## Usage

```go
log.SetDefault(log.NewLogger(log.NewTerminalHandler(os.Stdout, log.LevelInfo)))
log.Info("logger initialised")
```

***