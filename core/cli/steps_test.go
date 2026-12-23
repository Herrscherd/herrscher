package cli

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

func threeSteps() Steps {
	steps := NewSteps(
		NewStep("validate", clitext.HostAddStepValidate),
		NewStep("reach", clitext.HostAddStepReach),
		NewStep("key", clitext.HostAddStepKey),
	)
	steps.Pass("validate")
	steps.Refuse(errors.New("boom"), clitext.NewMessages(), i18n.English)
	return steps
}

func TestStepsMarkTheFirstUnfinishedStepAsFailed(t *testing.T) {
	steps := threeSteps()
	want := []StepState{StepDone, StepFailed, StepSkipped}
	for idx, state := range want {
		if steps.Entries[idx].State != state {
			t.Fatalf("step %d = %s, want %s: %+v", idx, steps.Entries[idx].State, state, steps.Entries)
		}
	}
}

func TestStepsCarryTheRefusalInTheirJSON(t *testing.T) {
	body, err := json.Marshal(threeSteps())
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Steps []struct {
			Step  string `json:"step"`
			State string `json:"state"`
		} `json:"steps"`
		Refusal struct {
			Text string `json:"text"`
		} `json:"refusal"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Steps) != 3 || decoded.Steps[1].State != "failed" || decoded.Refusal.Text != "boom" {
		t.Fatalf("the JSON must list the steps and the refusal, got %s", body)
	}
	if strings.Contains(string(body), "label") {
		t.Fatalf("the label is a catalog key, it must not leak into the JSON: %s", body)
	}
}

type settingNoticeError struct{}

func (settingNoticeError) Error() string { return "a setting is missing" }

func (settingNoticeError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSettingMissing, Args: []contracts.Arg{contracts.Text("Settings", "ssh")}}
}

func TestStepsCarryTheRefusalArgsWithTheirValues(t *testing.T) {
	steps := NewSteps(NewStep("reach", clitext.HostAddStepReach))
	steps.Refuse(settingNoticeError{}, clitext.NewMessages(), i18n.English)
	body, err := json.Marshal(steps)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Refusal struct {
			Args map[string]any `json:"args"`
		} `json:"refusal"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Refusal.Args["Settings"] != "ssh" {
		t.Fatalf("the refusal args must carry the setting name, got %s", body)
	}
}

func TestStepsTextNamesTheStepWhereTheCommandStopped(t *testing.T) {
	messages := clitext.NewMessages()
	steps := threeSteps()
	text, err := steps.Text(messages, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	want := "- validation: done\n- reaching the host over ssh: failed\n- host key: skipped\nstopped at step: reaching the host over ssh"
	if text != want {
		t.Fatalf("English report:\n%s\nwant:\n%s", text, want)
	}
	french, err := steps.Text(messages, i18n.French)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(french, "arrêté à l'étape : joindre l'hôte en ssh") {
		t.Fatalf("French report must name the stopping step, got:\n%s", french)
	}
}

func TestStoppedKeepsItsPartialOutputThroughLocalize(t *testing.T) {
	err := Stopped(errors.New("boom"), "partial report")
	shown := Localize(clitext.NewMessages(), err, i18n.English)
	if got := PartialOutputOf(shown); got != "partial report" {
		t.Fatalf("PartialOutputOf after Localize = %q, want the partial report", got)
	}
}

type keyedCauseError struct{}

func (keyedCauseError) Error() string { return "english cause" }

func (keyedCauseError) MessageKey() localized.Key { return clitext.HostAddStepReach }

func (keyedCauseError) MessageParams() localized.Params { return nil }

func TestStoppedLocalizesItsKeyedCauseAndKeepsThePartialOutput(t *testing.T) {
	err := Localize(clitext.NewMessages(), Stopped(keyedCauseError{}, "partial report"), i18n.French)
	if !strings.Contains(err.Error(), "joindre l'hôte en ssh") {
		t.Fatalf("the cause must be localized through the stop, got %q", err.Error())
	}
	if got := PartialOutputOf(err); got != "partial report" {
		t.Fatalf("PartialOutputOf = %q, want the partial report", got)
	}
}
