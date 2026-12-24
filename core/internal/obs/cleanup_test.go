package obs

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestLogCleanupToLogsOnlyAFailure(t *testing.T) {
	var out bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))
	LogCleanupTo(logger, nil)
	if out.Len() > 0 {
		t.Errorf("a cleanup that worked logs %q", out.String())
	}
	LogCleanupTo(logger, errors.New("disk gone"))
	if !strings.Contains(out.String(), "disk gone") {
		t.Errorf("log = %q, want the failure", out.String())
	}
}
