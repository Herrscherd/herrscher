package host

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
)

const prunerEnv = "PRUNER_API_KEY"

type readingStage struct {
	read chan error
}

func (s readingStage) Compact(ctx context.Context, req contracts.CompactRequest, _ func(contracts.BackendEvent)) (contracts.CompactResult, error) {
	_, err := req.History.ReadHistory(ctx)
	s.read <- err
	return contracts.CompactResult{}, err
}

func TestHangupDuringAHistoryReadReleasesTheStage(t *testing.T) {
	stage := readingStage{read: make(chan error, 1)}
	settings := withStage(compactSettings(92, "oak", contracts.CompactStageBackend), "oak", stage)
	f := newCompactFixture(t, backendfixture.Kind, policyOf(t, settings))
	askCompaction(t, f.driver, "")
	if frame := nextFrame(t, f); frame.T != historywire.EventRead {
		t.Fatalf("frame = %+v, want %s", frame, historywire.EventRead)
	}
	f.driver.link.HangUp()
	select {
	case err := <-stage.read:
		if !errors.Is(err, bridgelink.ErrGone) {
			t.Fatalf("stage error = %v, want bridgelink.ErrGone", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the compaction stage never finished")
	}
	expectNoFrame(t, f)
}

func missingCompactorSetting(t *testing.T) *compaction.SettingsError {
	t.Helper()
	settings := compactSettings(92, "oak", contracts.CompactStageBackend)
	settings.Compactors = []contracts.Plugin{{
		Manifest:  contracts.Manifest{Kind: "oak", Category: contracts.CategoryCompactor, Config: []contracts.Setting{{Key: "api_key", Env: prunerEnv, Required: true}}},
		Compactor: func(context.Context, contracts.PluginConfig) (contracts.Compactor, error) { return readingStage{}, nil },
	}}
	_, err := compaction.NewPolicy(t.Context(), settings)
	missing, ok := errors.AsType[*compaction.SettingsError](err)
	if !ok {
		t.Fatalf("NewPolicy = %v, want the settings error the operator boundary renders", err)
	}
	return missing
}

func TestMissingCompactorSettingKeepsStageAndRemedyAtTheOperator(t *testing.T) {
	cases := []struct {
		lang   i18n.Language
		remedy string
	}{
		{i18n.English, `compactStack "oak" failed: `},
		{i18n.English, "fix it or remove it from compactStack, then herrscher service restart"},
		{i18n.French, `compactStack "oak" a échoué : `},
		{i18n.French, "corrigez-la ou retirez-la de compactStack, puis herrscher service restart"},
	}
	missing := missingCompactorSetting(t)
	for _, tc := range cases {
		t.Run(tc.lang.String()+" "+tc.remedy, func(t *testing.T) {
			notice, err := contracts.NewRenderer().Render(tc.lang, missing.Notice())
			if err != nil {
				t.Fatalf("contracts render: %v", err)
			}
			got := localizeCompactorSettings(clitext.NewMessages(), tc.lang, missing).Error()
			if !strings.Contains(got, tc.remedy) || !strings.Contains(got, notice) {
				t.Fatalf("operator text = %q, want the stage, the remedy %q and the notice %q", got, tc.remedy, notice)
			}
		})
	}
}

func numberedEdits(count int) []contracts.HistoryEdit {
	edits := make([]contracts.HistoryEdit, count)
	for i := range edits {
		edits[i] = contracts.HistoryEdit{CallID: "c" + strconv.Itoa(i), Action: contracts.PruneCall}
	}
	return edits
}
