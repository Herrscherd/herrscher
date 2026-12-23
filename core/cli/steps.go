package cli

import (
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// StepState is the outcome of one step of a multi-step command.
type StepState string

// Outcomes a step can take, in the order a command runs them.
const (
	StepDone    StepState = "done"
	StepFailed  StepState = "failed"
	StepSkipped StepState = "skipped"
)

// Step is one named stage of a multi-step command with its outcome.
type Step struct {
	Name  string      `json:"step"`
	State StepState   `json:"state"`
	label clitext.Key `json:"-"`
}

// NewStep returns a step that has not run yet, labelled by the catalog key label.
func NewStep(name string, label clitext.Key) Step {
	return Step{Name: name, State: StepSkipped, label: label}
}

// Refusal is the typed reason a multi-step command stopped.
type Refusal struct {
	Code string         `json:"code"`
	Args map[string]any `json:"args,omitempty"`
	Text string         `json:"text"`
}

// Steps is the ordered outcome of a multi-step command, with its refusal when it stopped.
type Steps struct {
	Entries []Step   `json:"steps"`
	Refusal *Refusal `json:"refusal,omitempty"`
}

// NewSteps returns the steps of a command, none of them run yet.
func NewSteps(steps ...Step) Steps {
	return Steps{Entries: steps}
}

// Pass marks the step called name as done.
func (s *Steps) Pass(name string) {
	for idx := range s.Entries {
		if s.Entries[idx].Name == name {
			s.Entries[idx].State = StepDone
		}
	}
}

// Refuse records err as the refusal that stopped the command at its first unfinished step.
func (s *Steps) Refuse(err error, messages *clitext.Messages, lang i18n.Language) {
	s.stopAtFirstUnfinished()
	notice := contracts.NoticeOf(err)
	s.Refusal = &Refusal{Code: notice.Code.Key(), Args: argValues(notice.Args), Text: Localize(messages, err, lang).Error()}
}

func (s *Steps) stopAtFirstUnfinished() {
	for idx := range s.Entries {
		if s.Entries[idx].State != StepDone {
			s.Entries[idx].State = StepFailed
			return
		}
	}
}

// Text renders the steps as lines, ending with the step where the command stopped.
func (s *Steps) Text(messages *clitext.Messages, lang i18n.Language) (string, error) {
	var body strings.Builder
	for _, step := range s.Entries {
		row, err := step.row(messages, lang)
		if err != nil {
			return "", err
		}
		body.WriteString(row)
		body.WriteByte('\n')
	}
	if failed, ok := s.failed(); ok {
		label, err := messages.Text(lang, failed.label, nil)
		if err != nil {
			return "", err
		}
		stopped, err := messages.Text(lang, clitext.StepStopped, clitext.Params{clitext.ParamStep: label})
		if err != nil {
			return "", err
		}
		body.WriteString(stopped)
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

// Current returns the first step that has not passed, the one a command is running or stopped at.
func (s *Steps) Current() (Step, bool) {
	for _, step := range s.Entries {
		if step.State != StepDone {
			return step, true
		}
	}
	return Step{}, false
}

// Label renders the name of the step in lang.
func (st Step) Label(messages *clitext.Messages, lang i18n.Language) (string, error) {
	return messages.Text(lang, st.label, nil)
}

func (s *Steps) failed() (Step, bool) {
	for _, step := range s.Entries {
		if step.State == StepFailed {
			return step, true
		}
	}
	return Step{}, false
}

func (st Step) row(messages *clitext.Messages, lang i18n.Language) (string, error) {
	label, err := st.Label(messages, lang)
	if err != nil {
		return "", err
	}
	state, err := messages.Text(lang, stateKey(st.State), nil)
	if err != nil {
		return "", err
	}
	return messages.Text(lang, clitext.StepRow, clitext.Params{clitext.ParamStep: label, clitext.ParamState: state})
}

func stateKey(state StepState) clitext.Key {
	switch state {
	case StepDone:
		return clitext.StepStateDone
	case StepFailed:
		return clitext.StepStateFailed
	case StepSkipped:
		return clitext.StepStateSkipped
	}
	return ""
}

func argValues(args []contracts.Arg) map[string]any {
	if len(args) == 0 {
		return nil
	}
	values := make(map[string]any, len(args))
	for _, arg := range args {
		values[arg.Name()] = arg.Value()
	}
	return values
}
