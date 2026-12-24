package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type replaceOnLoadRunner struct {
	t        *testing.T
	store    *state.State
	name     string
	recreate bool
	replaced atomic.Bool
}

func (r *replaceOnLoadRunner) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	if slices.Equal(argv, runner.LoadArgv()) && r.replaced.CompareAndSwap(false, true) {
		r.swapHost()
	}
	return exec.CommandContext(ctx, valueTrue)
}

func (r *replaceOnLoadRunner) swapHost() {
	if _, err := r.store.RemoveHost(r.name); err != nil {
		r.t.Error(err)
	}
	if !r.recreate {
		return
	}
	if err := r.store.AddHost(state.Host{Name: r.name}); err != nil {
		r.t.Error(err)
	}
}

func (r *replaceOnLoadRunner) Copy(ctx context.Context, _, _ string) *exec.Cmd {
	return exec.CommandContext(ctx, valueTrue)
}

func (*replaceOnLoadRunner) Describe() string { return "fake" }

func TestHostCheckProbeRecordsNothingOnChangedHost(t *testing.T) {
	cases := []struct {
		name     string
		lang     i18n.Language
		recreate bool
	}{
		{name: "fr replaced", lang: i18n.French, recreate: true},
		{name: "en replaced", lang: i18n.English, recreate: true},
		{name: "fr removed", lang: i18n.French, recreate: false},
		{name: "en removed", lang: i18n.English, recreate: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runChangedHostCheck(t, tc.lang, tc.recreate)
		})
	}
}

func runChangedHostCheck(t *testing.T, lang i18n.Language, recreate bool) {
	t.Helper()
	const name = "build1"
	st := state.NewState(t.TempDir() + "/s.json")
	if err := st.AddHost(state.Host{Name: name}); err != nil {
		t.Fatal(err)
	}
	probe := &replaceOnLoadRunner{t: t, store: st, name: name, recreate: recreate}
	open := func(*clitext.Messages, languageSource, io.Writer, RuntimeLayout, *runner.SSHVersion, state.Host) (hostRunner, error) {
		return probe, nil
	}
	plan := checkPlan{open: open, rounds: checkRounds{version: checkTestRound, reach: checkTestRound, probe: checkTestRound}}
	ctx, cancel := context.WithTimeout(t.Context(), checkTestSafety)
	defer cancel()

	_, err := checkRegisteredHost(ctx, plan, clitext.NewMessages(), clitext.NewMessages(), fixedLanguageSource(lang), io.Discard, RuntimeLayout{}, runner.NewSSHVersion(), st, contracts.Input{Args: map[string]string{paramName: name}})
	requireReplacedAnswer(t, lang, err)
	host, found := st.FindHost(name)
	if !recreate {
		if found {
			t.Fatalf("a host removed during its probe is back in the store: %+v", host)
		}
		return
	}
	if got, want := hostJSON(t, host), hostJSON(t, state.Host{Name: name}); got != want {
		t.Fatalf("probe wrote onto the host that replaced the probed one:\n got %s\nwant %s", got, want)
	}
}

func requireReplacedAnswer(t *testing.T, lang i18n.Language, err error) {
	t.Helper()
	if !errors.Is(err, state.ErrHostReplaced) {
		t.Fatalf("check of a host changed during its probe answered %v, want state.ErrHostReplaced", err)
	}
	localized := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), lang, err).Error()
	if want := renderedNote(t, lang, clitext.HostFaultHostReplaced, nil); !strings.Contains(localized, want) {
		t.Fatalf("answer %q does not carry the localized text %q", localized, want)
	}
}

func hostJSON(t *testing.T, host state.Host) string {
	t.Helper()
	data, err := json.Marshal(host)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
