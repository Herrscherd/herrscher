package host

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func cloneOriginFixture(t *testing.T, origin string) (hostPlacer, string, string) {
	t.Helper()
	workspace := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "ssh.log")
	fakeSSH(t, "echo \"$@\" >> '"+logPath+"'\nexit 1")
	p := placerWith(t, state.Host{Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher", Projects: []string{"herrscher"}}, "")
	if err := p.st.SetWorkspace(workspace); err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(workspace, "herrscher")
	if err := os.MkdirAll(local, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), "git", "init", "-q", local).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	config := "\n[remote \"origin\"]\n\turl = " + origin + "\n"
	file, err := os.OpenFile(filepath.Join(local, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(config); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return p, "/srv/work/herrscher", logPath
}

func TestEnsureProjectRefusesAnOriginThatIsAnOptionBeforeCloning(t *testing.T) {
	p, repo, logPath := cloneOriginFixture(t, "-oProxyCommand=true")
	err := p.EnsureProject(t.Context(), "build1", "herrscher", repo)
	var refusal gitenv.OriginRefusalError
	if !errors.As(err, &refusal) {
		t.Fatalf("EnsureProject = %v, want an OriginRefusalError", err)
	}
	logged, readErr := os.ReadFile(logPath)
	if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
		t.Fatal(readErr)
	}
	if strings.Contains(string(logged), "clone") {
		t.Fatalf("a refused origin still reached the remote clone: %s", logged)
	}
}

func TestEnsureProjectClonesAnOriginAfterAnEndOfOptionsMarker(t *testing.T) {
	p, repo, logPath := cloneOriginFixture(t, "/srv/origins/herrscher")
	if err := p.EnsureProject(t.Context(), "build1", "herrscher", repo); err == nil {
		t.Fatal("the fake remote answers every command with a failure, EnsureProject must report it")
	}
	logged, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(logged), "'clone' '--' '/srv/origins/herrscher' '"+repo+"'") {
		t.Fatalf("the clone does not end its options before the origin: %s", logged)
	}
}
