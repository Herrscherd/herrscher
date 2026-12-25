package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

type scriptedDaemon struct {
	steps      []string
	buildErr   error
	restartErr error
}

func (d *scriptedDaemon) Build(_ context.Context, pull bool) (string, error) {
	step := "build"
	if pull {
		step = "pull and build"
	}
	d.steps = append(d.steps, step)
	return "abc1234", d.buildErr
}

func (d *scriptedDaemon) Restart(context.Context) error {
	d.steps = append(d.steps, "restart")
	return d.restartErr
}

func TestRebuildRestartsOnlyOnABinaryThatWasBuilt(t *testing.T) {
	broken := errors.New("compile boom")
	stuck := errors.New("no service manager")
	for name, c := range map[string]struct {
		daemon  scriptedDaemon
		pull    bool
		steps   []string
		version string
		err     error
	}{
		"with a pull":     {pull: true, steps: []string{"pull and build", "restart"}, version: "abc1234"},
		"without a pull":  {steps: []string{"build", "restart"}, version: "abc1234"},
		"a failed build":  {daemon: scriptedDaemon{buildErr: broken}, steps: []string{"build"}, err: broken},
		"a stuck restart": {daemon: scriptedDaemon{restartErr: stuck}, steps: []string{"build", "restart"}, err: stuck},
	} {
		t.Run(name, func(t *testing.T) {
			daemon := c.daemon
			version, err := Rebuild(t.Context(), &daemon, c.pull)
			if version != c.version || !errors.Is(err, c.err) {
				t.Fatalf("Rebuild = %q, %v, want %q, %v", version, err, c.version, c.err)
			}
			if !slices.Equal(daemon.steps, c.steps) {
				t.Fatalf("steps = %q, want %q", daemon.steps, c.steps)
			}
		})
	}
}

func TestAStuckRestartNamesTheVersionThatWasBuilt(t *testing.T) {
	_, err := Rebuild(t.Context(), &scriptedDaemon{restartErr: errors.New("no service manager")}, false)
	stuck, ok := errors.AsType[*RestartError](err)
	if !ok || stuck.Version != "abc1234" {
		t.Fatalf("err = %v, want a RestartError naming abc1234", err)
	}
}

func TestABuildWithoutACheckoutIsRefused(t *testing.T) {
	daemon := Installed{Source: func() string { return "" }, Messages: clitext.NewMessages(), Language: englishOperator}
	if _, err := daemon.Build(t.Context(), false); !errors.Is(err, ErrSourceNotSet) {
		t.Fatalf("err = %v, want ErrSourceNotSet", err)
	}
}

func TestABuildErrorComesBackInTheCallerLanguage(t *testing.T) {
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "go.mod"), []byte("module example.com/other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	messages := clitext.NewMessages()
	daemon := Installed{Source: func() string { return source }, Messages: messages, Language: englishOperator}
	for name, c := range map[string]struct {
		speaks func(context.Context) context.Context
		lang   i18n.Language
	}{
		"a French caller":      {speaks: inFrench, lang: i18n.French},
		"a caller without one": {speaks: inNoLanguage, lang: i18n.English},
	} {
		t.Run(name, func(t *testing.T) {
			want, err := messages.Text(c.lang, clitext.ServiceNotCheckoutWrongModule, clitext.Params{clitext.ParamPath: source})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := daemon.Build(c.speaks(t.Context()), false); err == nil || err.Error() != want {
				t.Fatalf("err = %v, want %q", err, want)
			}
		})
	}
}

func inFrench(ctx context.Context) context.Context { return clitext.WithCallerLanguage(ctx, "fr") }

func inNoLanguage(ctx context.Context) context.Context { return ctx }

func englishOperator() i18n.Language { return i18n.English }
