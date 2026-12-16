package logging

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

func TestRequestIDIsAddedFromContext(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		var buf bytes.Buffer
		logger := New(&buf, slog.LevelDebug, format).With("zone", "lake")
		ctx := WithRequestID(context.Background(), "0123456789abcdef0123456789abcdef")
		logger.InfoContext(ctx, "with id")
		logger.Info("without id")
		logger.WithGroup("g").InfoContext(ctx, "grouped", "k", 1)
		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		if len(lines) != 3 {
			t.Fatalf("%s: %d lines:\n%s", format, len(lines), buf.String())
		}
		if !strings.Contains(lines[0], "0123456789abcdef0123456789abcdef") || !strings.Contains(lines[0], "request_id") ||
			!strings.Contains(lines[0], "zone") {
			t.Errorf("%s: no request id or lost attrs: %s", format, lines[0])
		}
		if strings.Contains(lines[1], "request_id") {
			t.Errorf("%s: request id without one in the context: %s", format, lines[1])
		}
		if !strings.Contains(lines[2], "0123456789abcdef0123456789abcdef") {
			t.Errorf("%s: grouped logger lost the request id: %s", format, lines[2])
		}
	}
	if RequestID(context.Background()) != "" {
		t.Fatal("empty context has an id")
	}
}
