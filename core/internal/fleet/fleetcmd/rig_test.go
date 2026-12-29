package fleetcmd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	hostName       = "build1"
	hostTarget     = "me@build1"
	hostWorkspace  = "/srv/work"
	pinnedKey      = "SHA256:pinned"
	builtContent   = "herrscher"
	builtDigest    = "ba1309a50a9518aae6ae4fea4c6849bdf595ade586a2611fb51e1a50fd582534"
	provisionLimit = time.Minute
	round          = 20 * time.Second
	stallSeconds   = "60"
	reachLabel     = "reaching the host over ssh"
)

type machine func(ctx context.Context, argv []string) *exec.Cmd

func (m machine) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	return m(ctx, argv)
}

func (m machine) Copy(ctx context.Context, source, destination string) *exec.Cmd {
	return m(ctx, []string{"copy", source, destination})
}

func (machine) Describe() string { return "fake" }

func prints(ctx context.Context, text string) *exec.Cmd {
	return exec.CommandContext(ctx, "printf", "%s", text)
}

func obeying(ctx context.Context, argv []string) *exec.Cmd {
	switch argv[0] {
	case "uname":
		return prints(ctx, "Linux\nx86_64\n")
	case "pwd":
		return prints(ctx, "/home/me\n")
	case "sh":
		return prints(ctx, builtDigest+"  herrscher\n")
	}
	return exec.CommandContext(ctx, "true")
}

func refusing(ctx context.Context, _ []string) *exec.Cmd { return exec.CommandContext(ctx, "false") }

func stalled(ctx context.Context, _ []string) *exec.Cmd {
	return exec.CommandContext(ctx, "sleep", stallSeconds)
}

type checkout struct{}

func (checkout) Build(_ context.Context, path, _, _ string) error {
	return os.WriteFile(path, []byte(builtContent), 0o600)
}

func (checkout) Version(context.Context) string { return "abc1234" }

type link struct {
	run  machine
	scan error
}

func (l link) Open(fleet.Host) (fleet.Runner, error) { return l.run, nil }

func (l link) ScanKey(ctx context.Context, _ string) (runner.HostKey, error) {
	if err := errors.Join(ctx.Err(), l.scan); err != nil {
		return runner.HostKey{}, err
	}
	return runner.HostKey{Type: "ssh-ed25519", Line: "build1 ssh-ed25519 AAAA", Fingerprint: pinnedKey}, nil
}

type rig struct {
	store *state.State
	needs Needs
}

func newRig(t *testing.T, connect fleet.Connector, hosts ...fleet.Host) rig {
	t.Helper()
	return newRigOn(t, state.NewState(filepath.Join(t.TempDir(), "state.json")), connect, hosts...)
}

func newRigOn(t *testing.T, store *state.State, connect fleet.Connector, hosts ...fleet.Host) rig {
	t.Helper()
	for index := range hosts {
		if err := store.AddHost(hosts[index]); err != nil {
			t.Fatal(err)
		}
	}
	return rig{store: store, needs: Needs{
		Messages: clitext.NewMessages(),
		Lang:     func() i18n.Language { return i18n.English },
		Desk: fleet.NewDesk(fleet.Needs{
			Hosts:   store,
			Connect: connect,
			Source:  func() (fleet.Source, bool) { return checkout{}, true },
			Now:     time.Now,
			Rounds:  fleet.Rounds{Version: round, Reach: round, Probe: round},
		}),
		ProvisionLimit: provisionLimit,
		TailnetPort:    func() (int, error) { return 0, nil },
		NearImages:     func() bool { return false },
	}}
}

func (r rig) in(ctx context.Context, t *testing.T, lang i18n.Language, verb string, args map[string]string, asJSON bool) (string, error) {
	t.Helper()
	r.needs.Lang = func() i18n.Language { return lang }
	family, err := Family(r.needs)
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(r.needs.Messages)
	if err := reg.MountNative(family); err != nil {
		t.Fatal(err)
	}
	res, runErr := reg.Run(ctx, []string{FamilyName, verb}, command.Input{Args: args, JSON: asJSON})
	return cli.Render(r.needs.Messages, res, runErr, asJSON, lang)
}

func (r rig) run(t *testing.T, verb string, args map[string]string) (string, error) {
	t.Helper()
	return r.in(t.Context(), t, i18n.English, verb, args, false)
}

func (r rig) must(t *testing.T, verb string, args map[string]string) string {
	t.Helper()
	text, err := r.run(t, verb, args)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func (r rig) json(t *testing.T, verb string, args map[string]string, into any) {
	t.Helper()
	text, err := r.in(t.Context(), t, i18n.English, verb, args, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(text), into); err != nil {
		t.Fatalf("%s answered %q, not JSON: %v", verb, text, err)
	}
}

func openHost(name string) fleet.Host {
	return fleet.Host{AllProjects: true, Name: name, SSH: "me@" + name, Workspace: hostWorkspace}
}

func provisioned() fleet.Host {
	host := openHost(hostName)
	host.Version, host.Bin, host.GOOS, host.GOARCH = "abc1234", "/hs", "linux", "amd64"
	return host
}

func named(args ...string) map[string]string {
	given := map[string]string{paramName: hostName}
	for pair := range slices.Chunk(args, 2) {
		given[pair[0]] = pair[1]
	}
	return given
}

func adding(args ...string) map[string]string {
	given := named(paramSSH, hostTarget, paramWorkspace, hostWorkspace, paramAllowAll, "true")
	for pair := range slices.Chunk(args, 2) {
		given[pair[0]] = pair[1]
	}
	return given
}

func requireCode(t *testing.T, err error, want contracts.Code) contracts.Notice {
	t.Helper()
	notice := contracts.NoticeOf(err)
	if err == nil || notice.Code != want {
		t.Fatalf("the refusal answers %v, want %v: %v", notice.Code, want, err)
	}
	return notice
}
