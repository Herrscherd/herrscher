package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/fleet/fleetcmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
)

func addArgs(ssh, hostKey string) map[string]string {
	args := map[string]string{"name": "build1", "ssh": ssh, "workspace": "/srv/work", "allow-all-projects": "true"}
	if hostKey != "" {
		args["host-key"] = hostKey
	}
	return args
}

func unreachableTarget(t *testing.T) string {
	t.Helper()
	requireSSHTools(t)
	return fmt.Sprintf("ssh://me@127.0.0.1:%d", freePort(t))
}

func TestHostAddRefusesAShortRSAHostKeyAtTheKeyStep(t *testing.T) {
	target := startTestSSHDWithHostKey(t, "-t", "rsa", "-b", "1024").target(t)
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	_, err := runHostVerb(t, hostRegistryAt(t, st, testRuntime(t)), "add", addArgs(target, ""))
	if code := contracts.NoticeOf(err).Code; code != contracts.CodeHostKeyWeak {
		t.Fatalf("a short RSA host key answered %v (%v), want %v", code, err, contracts.CodeHostKeyWeak)
	}
}

func TestHostAddFailureCrossesTheSocket(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sock := testSocketPath(t, "add.sock")
	layout := isolatedRuntimeDir(t)
	target := unreachableTarget(t)
	reg := hostRegistryAt(t, state.NewState(filepath.Join(t.TempDir(), "state.json")), layout)
	daemontest.Serve(t, layout, sock, daemontest.DispatcherFunc(func(ctx context.Context, args []string) (string, error) {
		result, err := reg.Dispatch(ctx, args)
		return cli.Render(clitext.NewMessages(), result, err, true, i18n.English)
	}))

	add := []string{fleetcmd.FamilyName, "add", "--name", "build1", "--ssh", target, "--workspace", "/srv/work", "--allow-all-projects", "--json"}
	_, handled, err := daemonlink.Forward(ctx, layout, sock, add)
	partial, ok := errors.AsType[cli.PartialError](err)
	if !handled || !ok {
		t.Fatalf("socket returned handled=%v err=%v, want a stopped add", handled, err)
	}
	var decoded struct {
		Steps []struct {
			Step  string `json:"step"`
			State string `json:"state"`
		} `json:"steps"`
		Refusal *struct {
			Code string `json:"code"`
		} `json:"refusal"`
	}
	if decodeErr := json.Unmarshal([]byte(partial.PartialOutput()), &decoded); decodeErr != nil {
		t.Fatalf("the partial output must be the step report, got %q: %v", partial.PartialOutput(), decodeErr)
	}
	if len(decoded.Steps) != 6 || decoded.Steps[0].State != string(cli.StepDone) || decoded.Steps[1].Step != string(fleet.StepReach) || decoded.Steps[1].State != string(cli.StepFailed) {
		t.Fatalf("the report must show validation done and reach failed, got %+v", decoded.Steps)
	}
	if decoded.Refusal == nil || decoded.Refusal.Code != contracts.CodeHealthUnreachable.Key() {
		t.Fatalf("the report must carry the typed refusal, got %+v", decoded.Refusal)
	}
	if code := contracts.NoticeOf(err).Code; code != contracts.CodeHealthUnreachable {
		t.Fatalf("the socket must carry the typed notice, got %v", code)
	}
}
