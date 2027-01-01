package riskmodel

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

const settingName = "BANYAN_MODEL"

type model struct {
	answer string
	failed error
	asked  string
	config contracts.PluginConfig
	closed bool
}

func (m *model) Respond(_ context.Context, prompt contracts.Prompt, _ func(backend.Event)) (string, error) {
	m.asked = prompt.Content
	return m.answer, m.failed
}

func (m *model) Close() error {
	m.closed = true
	return nil
}

func (m *model) rater(env map[string]string) *Rater {
	declared := plugin.Plugin{
		Manifest: contracts.Manifest{Config: []contracts.Setting{{Key: "model", Env: settingName}, {Key: "home", Env: "BANYAN_HOME"}}},
		Backend: func(_ context.Context, config contracts.PluginConfig) (backend.Backend, error) {
			m.config = config
			return m, nil
		},
	}
	return raterOver(env, plugin.Plugin{}, declared)
}

func raterOver(env map[string]string, plugins ...plugin.Plugin) *Rater {
	return New(Needs{
		Messages: clitext.NewMessages(),
		Backends: func() []plugin.Plugin { return plugins },
		Getenv:   func(name string) string { return env[name] },
	})
}

func TestTheRiskIsTheWordOfTheModel(t *testing.T) {
	asked := &model{answer: "high"}
	rater := asked.rater(nil)
	if !rater.Configured() {
		t.Error("a rater with a backend says it has no model")
	}
	risk, err := rater.Rate(t.Context(), approval.Request{Tool: "Bash", Subject: "git push"})
	if err != nil || risk != approval.RiskHigh {
		t.Fatalf("Rate = %v, %v, want high", risk, err)
	}
	if !strings.HasSuffix(asked.asked, "\ntool: Bash\nsubject: git push") {
		t.Errorf("the model was asked %q, without the call at its end", asked.asked)
	}
	if !asked.closed {
		t.Error("the backend stays open after its answer")
	}
}

func TestWithoutAModelNobodyJudges(t *testing.T) {
	rater := raterOver(nil, plugin.Plugin{})
	if rater.Configured() {
		t.Error("a rater without a backend says it has a model")
	}
	if _, err := rater.Rate(t.Context(), approval.Request{Tool: "Bash"}); !errors.Is(err, approvaldesk.ErrNoJudge) {
		t.Errorf("Rate = %v, want ErrNoJudge", err)
	}
}

func TestTheModelNeverReadsASecret(t *testing.T) {
	for name, request := range map[string]approval.Request{
		"a shell command": {Tool: "Bash", Subject: "curl -H 'Authorization: Bearer hunter2' https://x.example"},
		"a masked verb":   {Tool: approval.VerbTool, Subject: "account add --key hunter2", Shown: "account add --key ***"},
	} {
		asked := &model{answer: "low"}
		if _, err := asked.rater(nil).Rate(t.Context(), request); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(asked.asked, "hunter2") {
			t.Errorf("%s: the model reads the secret in %q", name, asked.asked)
		}
	}
}

func TestAnAnswerThatIsNotALevelNamesEveryLevel(t *testing.T) {
	_, err := (&model{answer: "perhaps"}).rater(nil).Rate(t.Context(), approval.Request{Tool: "Bash"})
	if !errors.Is(err, errAnswerUnknown) {
		t.Fatalf("Rate = %v, want errAnswerUnknown", err)
	}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		text, _ := clitext.NewMessages().ErrorText(lang, err)
		for _, level := range riskNames() {
			if !strings.Contains(text, level) {
				t.Errorf("%s: %q does not name %s", lang, text, level)
			}
		}
	}
}

func TestAFailureOfTheModelIsReturned(t *testing.T) {
	down := errors.New("down")
	if _, err := (&model{failed: down}).rater(nil).Rate(t.Context(), approval.Request{Tool: "Bash"}); !errors.Is(err, down) {
		t.Errorf("Rate = %v, want the failure of the model", err)
	}
}

func TestTheCurationModelReplacesTheModelOfTheBackend(t *testing.T) {
	asked := &model{answer: "low"}
	env := map[string]string{settingName: "large", "BANYAN_HOME": "/srv/banyan", modelVar: "small"}
	if _, err := asked.rater(env).Rate(t.Context(), approval.Request{Tool: "Bash"}); err != nil {
		t.Fatal(err)
	}
	if got := asked.config.Settings; got["model"] != "small" || got["home"] != "/srv/banyan" {
		t.Errorf("the backend opens with %v, want the curation model and its own home", got)
	}
}
