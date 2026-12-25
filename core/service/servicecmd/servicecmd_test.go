package servicecmd

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

type fakeDaemon struct {
	version    string
	pulls      []bool
	restarts   int
	buildErr   error
	restartErr error
}

func (d *fakeDaemon) Build(_ context.Context, pull bool) (string, error) {
	d.pulls = append(d.pulls, pull)
	return d.version, d.buildErr
}

func (d *fakeDaemon) Restart(context.Context) error {
	d.restarts++
	return d.restartErr
}

func run(t *testing.T, daemon *fakeDaemon, args ...string) (string, error) {
	t.Helper()
	messages := clitext.NewMessages()
	family, err := Family(Needs{Messages: messages, Language: func() i18n.Language { return i18n.English }, Daemon: daemon})
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(messages)
	if err = reg.MountNative(family); err != nil {
		t.Fatal(err)
	}
	operator := authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal})
	res, err := reg.Dispatch(operator, append([]string{familyName}, args...))
	return cli.Render(messages, res, err, false, i18n.English)
}

func TestRestartBuildsNothing(t *testing.T) {
	daemon := &fakeDaemon{}
	out, err := run(t, daemon, "restart")
	if err != nil {
		t.Fatal(err)
	}
	if daemon.restarts != 1 || len(daemon.pulls) != 0 {
		t.Fatalf("restarts = %d, builds = %d, want one restart alone", daemon.restarts, len(daemon.pulls))
	}
	if !strings.Contains(out, "restarting the daemon") {
		t.Fatalf("reply = %q", out)
	}
}

func TestUpdatePullsUnlessToldNotTo(t *testing.T) {
	for name, c := range map[string]struct {
		args []string
		pull bool
	}{
		"by default":   {args: []string{"update"}, pull: true},
		"with no-pull": {args: []string{"update", "--no-pull"}, pull: false},
	} {
		t.Run(name, func(t *testing.T) {
			daemon := &fakeDaemon{version: "abc1234"}
			out, err := run(t, daemon, c.args...)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(daemon.pulls, []bool{c.pull}) || daemon.restarts != 1 {
				t.Fatalf("pulls = %v, restarts = %d", daemon.pulls, daemon.restarts)
			}
			if !strings.Contains(out, "abc1234") {
				t.Fatalf("reply = %q, want the version", out)
			}
		})
	}
}

func TestAnUpdateWhoseVersionIsUnreadableStillTellsItWasRebuilt(t *testing.T) {
	out, err := run(t, &fakeDaemon{}, "update")
	if err != nil || !strings.HasPrefix(out, "rebuilt, restarting the daemon") {
		t.Fatalf("reply = %q, %v, want the rebuild told without a version", out, err)
	}
	stuck := errors.New("no service manager")
	if _, err = run(t, &fakeDaemon{restartErr: stuck}, "update"); !errors.Is(err, stuck) || !strings.Contains(err.Error(), "rebuilt but restart failed") {
		t.Fatalf("err = %v, want the failed restart told without a version", err)
	}
}

func TestAnUpdateSaysWhichStepFailed(t *testing.T) {
	broken := errors.New("compile boom")
	stuck := errors.New("no service manager")
	for name, c := range map[string]struct {
		daemon   fakeDaemon
		cause    error
		restarts int
		says     string
	}{
		"the build":   {daemon: fakeDaemon{version: "abc1234", buildErr: broken}, cause: broken, says: "compile boom"},
		"the restart": {daemon: fakeDaemon{version: "abc1234", restartErr: stuck}, cause: stuck, restarts: 1, says: "abc1234"},
	} {
		t.Run(name, func(t *testing.T) {
			daemon := c.daemon
			_, err := run(t, &daemon, "update")
			if !errors.Is(err, c.cause) || !strings.Contains(err.Error(), c.says) {
				t.Fatalf("err = %v, want %v saying %q", err, c.cause, c.says)
			}
			if daemon.restarts != c.restarts {
				t.Fatalf("restarts = %d, want %d", daemon.restarts, c.restarts)
			}
		})
	}
}

func TestTheLocalClientReadsTheOptionsOfEachCommand(t *testing.T) {
	messages := clitext.NewMessages()
	update, err := ParseLocal(messages, "update", []string{"--no-pull", "--source", "/src"})
	if err != nil {
		t.Fatal(err)
	}
	if !update.Bool(ParamNoPull) || update.Get(ParamSource) != "/src" {
		t.Fatalf("update = %v %q", update.Bool(ParamNoPull), update.Get(ParamSource))
	}
	install, err := ParseLocal(messages, "install", []string{"--cmd", "agent-cmd", "--env-file", "/env"})
	if err != nil {
		t.Fatal(err)
	}
	if install.Get(ParamCmd) != "agent-cmd" || install.Get(ParamEnvFile) != "/env" {
		t.Fatalf("install = %q %q", install.Get(ParamCmd), install.Get(ParamEnvFile))
	}
	if _, err := ParseLocal(messages, "status", []string{"--cmd", "agent-cmd"}); err == nil {
		t.Fatal("status accepted the command that only install takes")
	}
}
