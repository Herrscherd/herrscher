package manager

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/gitenv"
)

func gateHandler(t *testing.T, dir, grain, why string) *Handler {
	t.Helper()
	h, _, localWT, _ := handlerWithHosts(t)
	localWT.path = dir
	h.SetGateResolver(func(string) (string, string) { return grain, why })
	return h
}

func TestSessionCreateGatesASessionWithoutAnAgent(t *testing.T) {
	dir := t.TempDir()
	h := gateHandler(t, dir, "tool", "")
	out, err := cli.Plain(h.sessionCreateRun(context.Background(), args("name", "demo", "approvals", "strict")))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if strings.Contains(out, "ungated") {
		t.Fatalf("warned about a session it did gate: %q", out)
	}
	buf, err := os.ReadFile(filepath.Join(dir, backendfixture.WorkspaceFile))
	if err != nil {
		t.Fatalf("no hook materialized: %v", err)
	}
	if !strings.Contains(string(buf), `"approve"`) || !strings.Contains(string(buf), `"failClosed": true`) {
		t.Fatalf("the workspace carries no fail-closed approval hook: %s", buf)
	}
}

func TestSessionCreateLeavesATrackedOwnedFileAlone(t *testing.T) {
	const kind, owned = "ownedprobe", ".ownedprobe/settings.json"
	backendfixture.DeclareOwning(&contracts.Default, kind, owned)
	dir := t.TempDir()
	h := gateHandler(t, dir, "tool", "")
	runGitIn(t, dir, "init", "-q")
	folder := filepath.Join(dir, filepath.Dir(owned))
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	tracked := filepath.Join(dir, owned)
	if err := os.WriteFile(tracked, []byte(`{"model":"repo"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, dir, "add", owned)
	runGitIn(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "track")
	if _, err := h.sessionCreateRun(context.Background(), args("name", "demo", "vendor", kind, "approvals", "ask")); err != nil {
		t.Fatalf("create must not refuse a tracked owned file the backend does not write: %v", err)
	}
	buf, err := os.ReadFile(tracked)
	if err != nil {
		t.Fatalf("the tracked settings.json disappeared: %v", err)
	}
	if string(buf) != `{"model":"repo"}` {
		t.Fatalf("the tracked settings.json was rewritten: %s", buf)
	}
}

func runGitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := gitenv.Command(t.Context(), append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestSessionCreateWarnsWhenTheVendorCannotEnforce(t *testing.T) {
	const kind = "unenforcedprobe"
	backendfixture.DeclareUnenforced(&contracts.Default, kind)
	dir := t.TempDir()
	h := gateHandler(t, dir, "", "agent exposes no permission hook")
	out, err := cli.Plain(h.sessionCreateRun(context.Background(), args("name", "demo", "vendor", kind, "approvals", "strict")))
	if err != nil {
		t.Fatalf("create must not refuse: %v", err)
	}
	if !strings.Contains(out, "agent exposes no permission hook") {
		t.Fatalf("the warning must carry the plugin's reason, got %q", out)
	}
	if !strings.Contains(out, "ungated") {
		t.Fatalf("the warning must say the session is ungated, got %q", out)
	}
	buf, err := os.ReadFile(filepath.Join(dir, backendfixture.WorkspaceFile))
	if err == nil && strings.Contains(string(buf), `"approve"`) {
		t.Fatalf("a vendor that cannot enforce must get no approval hook: %s", buf)
	}
}

func TestSessionCreateWarnsOnASharedSession(t *testing.T) {
	h := gateHandler(t, t.TempDir(), "tool", "")
	out, err := cli.Plain(h.sessionCreateRun(context.Background(), args("name", "demo", "approvals", "strict", "shared", "true")))
	if err != nil {
		t.Fatalf("create must not refuse: %v", err)
	}
	if !strings.Contains(out, "no isolated worktree") {
		t.Fatalf("got %q, want a warning about the missing worktree", out)
	}
}

func TestSessionCreateWarnsOnARemoteSessionWithoutAnAgent(t *testing.T) {
	h := gateHandler(t, t.TempDir(), "tool", "")
	out, err := cli.Plain(h.sessionCreateRun(context.Background(), args("name", "demo", "host", "build1", "approvals", "strict")))
	if err != nil {
		t.Fatalf("create must not refuse: %v", err)
	}
	if !strings.Contains(out, "no materialization channel") {
		t.Fatalf("got %q, want a warning about the remote host", out)
	}
}

func TestSessionCreateInstallsTheHookOnBypassWithoutWarning(t *testing.T) {
	dir := t.TempDir()
	h := gateHandler(t, dir, "tool", "")
	out, err := cli.Plain(h.sessionCreateRun(context.Background(), args("name", "demo", "approvals", "bypass")))
	if err != nil {
		t.Fatalf("create bypass: %v", err)
	}
	if strings.Contains(out, "ungated") {
		t.Fatalf("bypass warned about nothing, got %q", out)
	}
	if _, err := os.Stat(filepath.Join(dir, backendfixture.WorkspaceFile)); err != nil {
		t.Fatalf("bypass must keep the hook so its deny and never rules hold: %v", err)
	}
}

func TestSessionCreateWithNoResolverWarnsRatherThanAssumes(t *testing.T) {
	h, _, _, _ := handlerWithHosts(t)
	out, err := cli.Plain(h.sessionCreateRun(context.Background(), args("name", "demo", "approvals", "ask")))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !strings.Contains(out, "ungated") {
		t.Fatalf("got %q, want a warning", out)
	}
}

func TestSessionCreateGatesASessionWithoutVendorThroughTheBackendItLaunches(t *testing.T) {
	t.Setenv("HERRSCHER_BACKEND", "")
	dir := t.TempDir()
	h := gateHandler(t, dir, "tool", "")
	h.resolveVendor = func(vendor, _, _ string) (string, error) {
		if vendor == "" {
			return "banyan", nil
		}
		return vendor, nil
	}
	if _, err := h.sessionCreateRun(context.Background(), args("name", "demo", "approvals", "strict")); err != nil {
		t.Fatalf("create a session without vendor: %v", err)
	}
	buf, err := os.ReadFile(filepath.Join(dir, backendfixture.WorkspaceFile))
	if err != nil {
		t.Fatalf("no workspace prepared for the launched backend: %v", err)
	}
	if !strings.Contains(string(buf), `"approve"`) {
		t.Fatalf("the workspace carries no approval hook: %s", buf)
	}
}
