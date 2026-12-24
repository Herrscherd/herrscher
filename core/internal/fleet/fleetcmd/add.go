package fleetcmd

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
)

type addOutcome struct {
	cli.Steps

	Host        string `json:"host"`
	Registered  bool   `json:"registered"`
	SSH         string `json:"ssh"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Version     string `json:"version,omitempty"`
	GOOS        string `json:"goos,omitempty"`
	GOARCH      string `json:"goarch,omitempty"`

	key runner.HostKey
}

func newAddOutcome(name, target string) *addOutcome {
	return &addOutcome{
		Host: name,
		SSH:  target,
		Steps: cli.NewSteps(
			cli.NewStep(string(fleet.StepValidate), clitext.HostAddStepValidate),
			cli.NewStep(string(fleet.StepReach), clitext.HostAddStepReach),
			cli.NewStep(string(fleet.StepKey), clitext.HostAddStepKey),
			cli.NewStep(string(fleet.StepKnownHosts), clitext.HostAddStepKnownHosts),
			cli.NewStep(string(fleet.StepProvision), clitext.HostAddStepProvision),
			cli.NewStep(string(fleet.StepRegister), clitext.HostAddStepRegister),
		),
	}
}

// RenderText returns the sentence that follows an add that went through, or the key to confirm.
func (o *addOutcome) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	if !o.Registered {
		return presentedKey(messages, lang, o.Host, o.key), nil
	}
	return fmt.Sprintf("registered %s (%s, %s/%s, herrscher %s)", o.Host, o.SSH, o.GOOS, o.GOARCH, o.Version), nil
}

func (o *addOutcome) record(added *fleet.Added) {
	o.key, o.Fingerprint = added.Key, added.Key.Fingerprint
	if added.Registered {
		o.Registered, o.Version, o.GOOS, o.GOARCH = true, added.Host.Version, added.Host.GOOS, added.Host.GOARCH
	}
}

func (c commands) addLimit() time.Duration {
	return keyScanLimit + c.ProvisionLimit
}

func (c commands) addRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	outcome := newAddOutcome(nameOf(input), strings.TrimSpace(input.Get(paramSSH)))
	if err := c.add(ctx, input, outcome); err != nil {
		stopped := c.interrupted(outcome, err)
		outcome.Refuse(stopped, c.Messages, c.Lang())
		return contracts.Result{}, cli.Stopped(stopped, cli.Rendered(outcome, outcome.Text))
	}
	return cli.Rendered(outcome, outcome.RenderText), nil
}

func (c commands) add(ctx context.Context, input contracts.Input, outcome *addOutcome) error {
	change, err := changeOf(input)
	if err != nil {
		return err
	}
	candidate := fleet.Candidate{
		Name:      outcome.Host,
		SSH:       outcome.SSH,
		Workspace: strings.TrimSpace(input.Get(paramWorkspace)),
		Key:       strings.TrimSpace(input.Get(paramHostKey)),
		Settings:  change,
	}
	added, err := c.Desk.Add(ctx, &candidate, func(step fleet.Step) { outcome.Pass(string(step)) })
	outcome.record(&added)
	if err != nil {
		return refusedAdd(err, outcome, input)
	}
	return nil
}

func refusedAdd(err error, outcome *addOutcome, input contracts.Input) error {
	if left, ok := errors.AsType[*fleet.UncleanError](err); ok {
		cause := refusedAdd(left.Cause, outcome, input)
		return &stoppedError{cause: cause, key: clitext.AddCleanup, params: clitext.Params{clitext.ParamCleanup: left.Cleanup.Error()}, detail: func(messages *clitext.Messages, lang i18n.Language) string {
			return messages.CauseDetail(lang, cause)
		}}
	}
	if _, told := errors.AsType[contracts.NoticeError](err); told {
		return err
	}
	step, _ := outcome.Current()
	host, reason := contracts.Text("Host", outcome.Host), contracts.Text("Reason", err.Error())
	switch fleet.Step(step.Name) {
	case fleet.StepReach:
		if errors.Is(err, context.Canceled) {
			return err
		}
		return refusedWith(err, contracts.CodeHealthUnreachable, reason)
	case fleet.StepKey:
		return refusedKey(err, host, input)
	case fleet.StepProvision:
		return refusedWith(err, contracts.CodeHostProvisionFailed, host, reason)
	case fleet.StepRegister:
		return refusedWith(err, contracts.CodeHostRegisterFailed, host, reason)
	case fleet.StepValidate, fleet.StepKnownHosts:
	}
	return refusedInput(err, input)
}

func refusedKey(err error, host contracts.Arg, input contracts.Input) error {
	switch {
	case errors.Is(err, runner.ErrRSAKeyTooShort):
		return refusedWith(err, contracts.CodeHostKeyWeak, host)
	case errors.Is(err, fleet.ErrKeyMismatch):
		return refusedWith(err, contracts.CodeHostKeyMismatch, host)
	}
	return refusedInput(err, input)
}

func (c commands) interrupted(outcome *addOutcome, err error) error {
	step, _ := outcome.Current()
	at := func(messages *clitext.Messages, lang i18n.Language) string { return stoppedAt(messages, step, lang) }
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return &stoppedError{cause: err, key: clitext.AddDeadline, params: clitext.Params{clitext.ParamLimit: c.addLimit().String()}, detail: at}
	case errors.Is(err, context.Canceled):
		return &stoppedError{cause: err, key: clitext.AddCancelled, detail: at}
	}
	return err
}

func stoppedAt(messages *clitext.Messages, step cli.Step, lang i18n.Language) string {
	label, err := step.Label(messages, lang)
	if err != nil {
		return ""
	}
	stopped, err := messages.Text(lang, clitext.StepStopped, clitext.Params{clitext.ParamStep: label})
	if err != nil {
		return ""
	}
	return " (" + stopped + ")"
}

type stoppedError struct {
	cause  error
	key    clitext.Key
	params clitext.Params
	detail func(messages *clitext.Messages, lang i18n.Language) string
}

func (e *stoppedError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *stoppedError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(e.key, e.params) + e.detail(messages, lang)
}

func (e *stoppedError) Unwrap() error { return e.cause }

func (e *stoppedError) Notice() contracts.Notice { return contracts.NoticeOf(e.cause) }

func (*stoppedError) Phrased() {}
