package observe

import (
	"context"
	"log/slog"
	"os"

	"trpc.group/trpc-go/trpc-go/log"

	"github.com/EthanShen10086/earnings-sync/internal/redact"
)

// newLogger writes redacted JSON to stdout and mirrors records to trpc-go/log.
func newLogger() *slog.Logger {
	jsonHandler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if redact.Key(a.Key) {
				return slog.String(a.Key, "[REDACTED]")
			}
			if a.Value.Kind() == slog.KindString {
				return slog.String(a.Key, redact.String(a.Value.String()))
			}
			return a
		},
	})
	return slog.New(&teeHandler{json: jsonHandler})
}

type teeHandler struct {
	json slog.Handler
}

func (h *teeHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.json.Enabled(ctx, level)
}

func (h *teeHandler) Handle(ctx context.Context, r slog.Record) error {
	if err := h.json.Handle(ctx, r); err != nil {
		return err
	}
	fields := make([]log.Field, 0, r.NumAttrs()+1)
	r.Attrs(func(a slog.Attr) bool {
		val := a.Value.Any()
		if redact.Key(a.Key) {
			val = "[REDACTED]"
		} else if s, ok := val.(string); ok {
			val = redact.String(s)
		}
		fields = append(fields, log.Field{Key: a.Key, Value: val})
		return true
	})
	logger := log.With(fields...)
	msg := redact.String(r.Message)
	switch {
	case r.Level >= slog.LevelError:
		logger.Error(msg)
	case r.Level >= slog.LevelWarn:
		logger.Warn(msg)
	case r.Level >= slog.LevelInfo:
		logger.Info(msg)
	default:
		logger.Debug(msg)
	}
	return nil
}

func (h *teeHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &teeHandler{json: h.json.WithAttrs(attrs)}
}

func (h *teeHandler) WithGroup(name string) slog.Handler {
	return &teeHandler{json: h.json.WithGroup(name)}
}
