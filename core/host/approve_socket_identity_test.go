//go:build !windows

package host

import (
	"context"
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestSocketRefusesASessionAskingForAnotherSession(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	menus := &menuRecorder{menus: make(chan []contracts.Choice, 4)}
	sock := startApprovalSocket(t, newApprovalRegistry(t, menus))
	ownToken := os.Getenv(envx.SessionTokenVar)
	argv := []string{"approve", "ask", "--session", "other", "--tool", "Bash", "--subject", "git push"}
	_, err := daemonlink.Dispatch(authz.WithCallerToken(ctx, ownToken), isolatedRuntimeDir(t), sock, argv)
	if err == nil {
		t.Fatal("a session's token answered an approval for a different session over the socket")
	}
}
