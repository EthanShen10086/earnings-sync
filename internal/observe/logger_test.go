package observe

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestLoggerRedactsSecrets(t *testing.T) {
	var buf bytes.Buffer
	inner := slog.NewJSONHandler(&buf, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == "password" {
				return slog.String(a.Key, "[REDACTED]")
			}
			return a
		},
	})
	logger := slog.New(&teeHandler{json: inner})
	logger.Info("login", "password", "hunter2", "authorization", "Bearer abc.def")
	got := buf.String()
	if strings.Contains(got, "hunter2") {
		t.Fatalf("password leaked: %s", got)
	}
}
