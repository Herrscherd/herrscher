//go:build !windows

package host

import (
	"context"
	"io"
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/control"
)

func TestSocketRefusesASessionAskingForAnotherSession(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	menus := &menuRecorder{menus: make(chan []contracts.Choice, 4)}
	sock := startApprovalSocket(ctx, t, newApprovalRegistry(t, approvalTab, menus))
	ownToken := os.Getenv(control.ApprovalKeyVar)
	argv := []string{"approve", "ask", "--session", "other", "--tool", "Bash", "--subject", "git push"}
	_, _, err := dispatchLiveCommand(authz.WithCallerToken(ctx, ownToken), clitext.NewMessages(), isolatedRuntimeDir(t), sock, argv)
	if err == nil {
		t.Fatal("a session's token answered an approval for a different session over the socket")
	}
}
