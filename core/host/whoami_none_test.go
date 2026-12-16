package host

import (
	"context"
	"encoding/json"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestWhoamiNamesAHumanWithNoAssignmentNone(t *testing.T) {
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	out, err := whoamiDaemonOut(ctx, clitext.NewMessages(), i18n.English, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Role string `json:"role"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if report.Role != "none" {
		t.Fatalf("whoami of a human with no role reports role %q, want none:\n%s", report.Role, out)
	}
}
