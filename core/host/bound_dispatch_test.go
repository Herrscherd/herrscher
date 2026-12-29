package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAnUnreconciledCommandIsCutAtItsDeclaredBound(t *testing.T) {
	var failures []error
	reg := cli.NewRegistry(clitext.NewMessages())
	hang := func(ctx context.Context, _ command.Input) (contracts.Result, error) {
		<-ctx.Done()
		return contracts.Result{}, ctx.Err()
	}
	leaf := command.Leaf(cli.TreeName("hang", &failures), contracts.EffectRead, hang).Bound(50 * time.Millisecond).Reconciled(false)
	if err := reg.MountNative(command.Family(cli.TreeName("probe", &failures), contracts.RoleOperator, leaf)); err != nil {
		t.Fatal(err)
	}
	if len(failures) > 0 {
		t.Fatal(failures)
	}
	h := authzHubOver(t, authzState(t, nil, nil), reg)
	done := make(chan error, 1)
	go func() {
		_, err := h.dispatchAuthorized(t.Context(), []string{"probe", "hang"})
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("the command returned %v, want its declared bound to cut it", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("an unreconciled command ran past its declared bound")
	}
}
