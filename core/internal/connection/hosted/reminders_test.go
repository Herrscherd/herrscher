package hosted

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func deliveryLog(err error) string {
	var out bytes.Buffer
	logDelivery(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})), false, err)
	return out.String()
}

func TestAHeldConnectorNoticeIsLoggedAsDebugNotAsAWarning(t *testing.T) {
	logged := deliveryLog(ErrQuietHours)
	if !strings.Contains(logged, "level=DEBUG") || !strings.Contains(logged, "held by the quiet window") || strings.Contains(logged, "level=WARN") {
		t.Fatalf("a connector notice held by the quiet window logged %q, want one debug line", logged)
	}
}

func TestAConnectorNoticeNotHeardOutsideTheWindowIsAWarning(t *testing.T) {
	if logged := deliveryLog(nil); !strings.Contains(logged, "level=WARN") {
		t.Fatalf("a connector notice not heard outside the window logged %q, want a warning", logged)
	}
}

func TestAConnectorNoticeThatFailedLogsItsReason(t *testing.T) {
	if logged := deliveryLog(errors.New("the gateway refused the post")); !strings.Contains(logged, "the gateway refused the post") {
		t.Fatalf("a connector notice that failed logged %q, want its reason", logged)
	}
}
