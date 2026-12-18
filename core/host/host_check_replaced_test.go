package host

import (
	"context"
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
	replaced atomic.Bool
}

func (r *replaceOnLoadRunner) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	if slices.Equal(argv, runner.LoadArgv()) && r.replaced.CompareAndSwap(false, true) {
		r.replaceHost()
	}
	return exec.CommandContext(ctx, valueTrue)
}

func (r *replaceOnLoadRunner) replaceHost() {
	if _, err := r.store.RemoveHost(r.name); err != nil {
		r.t.Error(err)
	}
	if err := r.store.AddHost(state.Host{Name: r.name}); err != nil {
		r.t.Error(err)
	}
}

func (r *replaceOnLoadRunner) Copy(ctx context.Context, _, _ string) *exec.Cmd {
	return exec.CommandContext(ctx, valueTrue)
}

func (*replaceOnLoadRunner) Describe() string { return "fake" }

func TestHostCheckProbeRecordsNothingOnReplacedHost(t *testing.T) {
	for _, tc := range []langCase{{name: "fr", lang: i18n.French}, {name: "en", lang: i18n.English}} {
		t.Run(tc.name, func(t *testing.T) {
			const name = "build1"
			st := state.NewState(t.TempDir() + "/s.json")
			if err := st.AddHost(state.Host{Name: name}); err != nil {
				t.Fatal(err)
			}
			probe := &replaceOnLoadRunner{t: t, store: st, name: name}
			open := func(*hostMessages, languageSource, io.Writer, RuntimeLayout, state.Host) (hostRunner, error) {
				return probe, nil
			}
			plan := checkPlan{open: open, rounds: checkRounds{version: checkTestRound, reach: checkTestRound, probe: checkTestRound}, incarnations: watchHostIncarnations(st)}
			ctx, cancel := context.WithTimeout(t.Context(), checkTestSafety)
			defer cancel()

			_, err := checkRegisteredHost(ctx, plan, newHostMessages(), clitext.NewMessages(), fixedLanguageSource(tc.lang), io.Discard, RuntimeLayout{}, st, contracts.Input{Args: map[string]string{paramName: name}})
			if !errors.Is(err, errHostReplaced) {
				t.Fatalf("check of a host replaced during its probe answered %v, want errHostReplaced", err)
			}
			localized := localizeHostError(newHostMessages(), clitext.NewMessages(), tc.lang, err).Error()
			if want := renderedNote(t, tc.lang, clitext.HostFaultHostReplaced, nil); !strings.Contains(localized, want) {
				t.Fatalf("answer %q does not carry the localized text %q", localized, want)
			}
			host, _ := st.FindHost(name)
			if host.Reachable != nil || host.ReachableAt != nil || host.LoadAt != nil || host.ResourcesAt != nil {
				t.Fatalf("probe wrote onto the host that replaced the probed one: %+v", host)
			}
		})
	}
}
