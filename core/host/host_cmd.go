package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/service"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	addStepValidate   = "validate"
	addStepReach      = "reach"
	addStepKey        = "key"
	addStepKnownHosts = "known-hosts"
	addStepProvision  = "provision"
	addStepRegister   = "register"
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
	key         runner.HostKey
}

func newAddOutcome(host state.Host) addOutcome {
	return addOutcome{
		Host: host.Name,
		SSH:  host.SSH,
		Steps: cli.NewSteps(
			cli.NewStep(addStepValidate, clitext.HostAddStepValidate),
			cli.NewStep(addStepReach, clitext.HostAddStepReach),
			cli.NewStep(addStepKey, clitext.HostAddStepKey),
			cli.NewStep(addStepKnownHosts, clitext.HostAddStepKnownHosts),
			cli.NewStep(addStepProvision, clitext.HostAddStepProvision),
			cli.NewStep(addStepRegister, clitext.HostAddStepRegister),
		),
	}
}

func (o *addOutcome) RenderText(cliMessages *clitext.Messages, lang i18n.Language) (string, error) {
	if !o.Registered {
		return presentedKey(cliMessages, lang, o.Host, o.key), nil
	}
	return fmt.Sprintf("registered %s (%s, %s/%s, herrscher %s)", o.Host, o.SSH, o.GOOS, o.GOARCH, o.Version), nil
}

func (o *addOutcome) result() contracts.Result {
	return cli.Rendered(o, o.RenderText)
}

func (o *addOutcome) stoppedResult() contracts.Result {
	return cli.Rendered(o, o.Text)
}

func (o *addOutcome) stop(err error, cliMessages *clitext.Messages, lang i18n.Language) error {
	o.Refuse(err, cliMessages, lang)
	return cli.Stopped(err, o.stoppedResult())
}

func interruptedAdd(messages *clitext.Messages, cliMessages *clitext.Messages, outcome *addOutcome, err error) error {
	step, _ := outcome.Current()
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return stoppedHostAdd(step, err, clitext.AddDeadline, map[string]any{clitext.ParamLimit: hostAddLimit.String()})
	case errors.Is(err, context.Canceled):
		return stoppedHostAdd(step, err, clitext.AddCancelled, nil)
	}
	return err
}

type hostStepError struct {
	cause  error
	key    clitext.Key
	params clitext.Params
	detail func(messages *clitext.Messages, lang i18n.Language) string
}

func (e *hostStepError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *hostStepError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(e.key, e.params) + e.detail(messages, lang)
}

func (e *hostStepError) Unwrap() error { return e.cause }

func (e *hostStepError) Notice() contracts.Notice {
	return contracts.NoticeOf(e.cause)
}

func (*hostStepError) Phrased() {}

func stoppedHostAdd(step cli.Step, cause error, key clitext.Key, params clitext.Params) error {
	return &hostStepError{cause: cause, key: key, params: params, detail: func(messages *clitext.Messages, lang i18n.Language) string {
		return stoppedAtStep(messages, step, lang)
	}}
}

func stoppedAtStep(cliMessages *clitext.Messages, step cli.Step, lang i18n.Language) string {
	label, err := step.Label(cliMessages, lang)
	if err != nil {
		return ""
	}
	stopped, err := cliMessages.Text(lang, clitext.StepStopped, clitext.Params{clitext.ParamStep: label})
	if err != nil {
		return ""
	}
	return " (" + stopped + ")"
}

func addHost(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, sshVersion *runner.SSHVersion, hostState *state.State, input contracts.Input) (addOutcome, error) {
	host := state.Host{
		Name:      hostNameOf(input),
		SSH:       strings.TrimSpace(input.Get(paramSSH)),
		Workspace: strings.TrimSpace(input.Get(paramWorkspace)),
	}
	outcome := newAddOutcome(host)
	err := runAddSteps(ctx, messages, cliMessages, lang, warn, layout, sshVersion, hostState, input, &host, &outcome)
	return outcome, err
}

func runAddSteps(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, sshVersion *runner.SSHVersion, hostState *state.State, input contracts.Input, host *state.Host, outcome *addOutcome) error {
	if err := checkNewHost(hostState, *host); err != nil {
		return err
	}
	if !projectsDeclared(input) {
		return fieldRefusalError{field: paramAllowProject, cause: errProjectsRequired}
	}
	if err := applySettings(host, input); err != nil {
		return err
	}
	outcome.SSH = host.SSH
	outcome.Pass(addStepValidate)
	key, err := runner.ScanHostKey(ctx, host.SSH, sshVersion)
	if err != nil {
		return reachFailure(ctx, err)
	}
	outcome.Pass(addStepReach)
	if strengthErr := runner.CheckHostKeyStrength(ctx, key); strengthErr != nil {
		return hostKeyStrengthFailure(host.Name, strengthErr)
	}
	outcome.Fingerprint, outcome.key = key.Fingerprint, key
	given := strings.TrimSpace(input.Get(paramHostKey))
	if given == "" {
		outcome.Pass(addStepKey)
		return nil
	}
	if keyErr := checkGivenKey(given, key); keyErr != nil {
		return givenKeyFailure(host.Name, given, keyErr)
	}
	outcome.Pass(addStepKey)
	final := hostState.KnownHostsFile(host.Name)
	pin, pinErr := runner.StagePinHostKey(final, key)
	if pinErr != nil {
		return knownHostsStepFailure(final, pinErr)
	}
	outcome.Pass(addStepKnownHosts)
	host.HostKey, host.KnownHosts = key.Fingerprint, pin.Path()
	provisioned, err := provisionAdded(ctx, messages, cliMessages, lang, warn, layout, sshVersion, *host, hostState.SourceDir())
	if err != nil {
		return abandonPin(pin, err)
	}
	outcome.Pass(addStepProvision)
	provisioned.KnownHosts = final
	if err := registerAdded(messages, hostState, provisioned, pin); err != nil {
		return err
	}
	outcome.Pass(addStepRegister)
	outcome.Registered, outcome.Version, outcome.GOOS, outcome.GOARCH = true, provisioned.Version, provisioned.GOOS, provisioned.GOARCH
	return nil
}

func reachFailure(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		err = ctxErr
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	return unreachableRefusalError{cause: err}
}

func registerAdded(messages *clitext.Messages, hostState *state.State, host state.Host, pin *atomicfile.Staged) error {
	if err := hostState.AddHost(host); err != nil {
		return abandonPin(pin, registerRefusal(host.Name, err))
	}
	if err := pin.Commit(); err != nil {
		_, removeErr := hostState.RemoveHost(host.Name)
		return withCleanup(hostStepFailure(contracts.CodeHostRegisterFailed, host.Name, err), removeErr)
	}
	return nil
}

func registerRefusal(name string, err error) error {
	if errors.Is(err, state.ErrHostExists) {
		return &hostExistsError{Name: name}
	}
	return hostStepFailure(contracts.CodeHostRegisterFailed, name, err)
}

func abandonPin(pin *atomicfile.Staged, cause error) error {
	return withCleanup(cause, pin.Abort())
}

func withCleanup(cause, cleanupErr error) error {
	if cleanupErr == nil {
		return cause
	}
	return &hostStepError{cause: cause, key: clitext.AddCleanup, params: clitext.Params{clitext.ParamCleanup: cleanupErr.Error()}, detail: func(messages *clitext.Messages, lang i18n.Language) string {
		return messages.CauseDetail(i18n.Resolve(lang), cause)
	}}
}

func provisionAdded(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, sshVersion *runner.SSHVersion, host state.Host, src string) (state.Host, error) {
	run, err := runnerFor(messages, lang, warn, layout, sshVersion, host)
	if err != nil {
		return host, hostStepFailure(contracts.CodeHostProvisionFailed, host.Name, err)
	}
	provisioned, err := provisionHost(ctx, messages, cliMessages, lang, run, host, src)
	if err != nil {
		return host, hostStepFailure(contracts.CodeHostProvisionFailed, host.Name, err)
	}
	return provisioned, nil
}

func checkNewHost(hostState *state.State, host state.Host) error {
	if host.Name == "" {
		return errHostNameMissing
	}
	if host.Name == state.LocalHost {
		return errLocalHostReserved
	}
	if host.SSH == "" {
		return &hostNeedsSSHError{Name: host.Name, Setting: paramSSH}
	}
	if strings.HasPrefix(host.SSH, "-") {
		return fieldRefusalError{field: paramSSH, value: host.SSH, cause: errSSHTargetDash}
	}
	if !strings.HasPrefix(host.Workspace, "/") {
		return &hostWorkspaceError{Name: host.Name, Workspace: host.Workspace}
	}
	if _, exists := hostState.FindHost(host.Name); exists {
		return &hostExistsError{Name: host.Name}
	}
	return nil
}

type hostListing struct {
	hosts    []state.Host
	sessions []int
}

func snapshotHostListing(store *state.State) hostListing {
	hosts := store.SnapshotHosts()
	sort.Slice(hosts, func(i, j int) bool { return hosts[i].Name < hosts[j].Name })
	sessions := make([]int, len(hosts))
	for idx := range hosts {
		sessions[idx] = store.SessionsOn(hosts[idx].Name)
	}
	return hostListing{hosts: hosts, sessions: sessions}
}

func (l hostListing) MarshalJSON() ([]byte, error) {
	return json.Marshal(l.hosts)
}

func (l hostListing) RenderText(cliMessages *clitext.Messages, lang i18n.Language) (string, error) {
	var body strings.Builder
	fmt.Fprintln(&body, textOrError(cliMessages.Text(lang, clitext.HostLocalRow, nil)))
	for idx := range l.hosts {
		host := &l.hosts[idx]
		fmt.Fprintln(&body, textOrError(cliMessages.Text(lang, clitext.HostListRow, clitext.Params{clitext.ParamName: host.Name, clitext.ParamSSH: host.SSH, clitext.ParamWorkspace: host.Workspace, clitext.ParamVersion: orAbsent(cliMessages, lang, host.Version), clitext.ParamGOOS: host.GOOS, clitext.ParamGOARCH: host.GOARCH})))
		fmt.Fprintf(&body, "%s\n", hostKeyLine(cliMessages, lang, *host, l.sessions[idx]))
		fmt.Fprintf(&body, "  %s\n", resourcesText(cliMessages, lang, host.Cores, host.MemoryBytes))
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

const (
	hostCheckRoundLimit = 20 * time.Second
	hostCheckReachLimit = 2 * hostCheckRoundLimit
	hostCheckLimit      = hostCheckRoundLimit + hostCheckReachLimit + hostCheckRoundLimit
)

type checkRounds struct {
	version time.Duration
	reach   time.Duration
	probe   time.Duration
}

type checkPlan struct {
	open   runnerOpener
	rounds checkRounds
}

func defaultCheckRounds() checkRounds {
	return checkRounds{version: hostCheckRoundLimit, reach: hostCheckReachLimit, probe: hostCheckRoundLimit}
}

func withinRound(ctx context.Context, round time.Duration, step func(context.Context)) {
	ctx, cancel := context.WithTimeout(ctx, round)
	defer cancel()
	step(ctx)
}

func checkRegisteredHost(ctx context.Context, plan checkPlan, messages *clitext.Messages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, sshVersion *runner.SSHVersion, store *state.State, input contracts.Input) (hostReport, error) {
	name := targetHostName(store, input)
	generation := store.HostGeneration(name)
	host, ok := store.FindHost(name)
	if !ok {
		return hostReport{}, unknownHost(store, name, "check")
	}
	run, err := plan.open(messages, lang, warn, layout, sshVersion, host)
	if err != nil {
		return hostReport{}, err
	}
	var version string
	withinRound(ctx, plan.rounds.version, func(roundCtx context.Context) {
		version = sourceVersionOf(roundCtx, store)
	})
	measuredAt := time.Now()
	var rep hostReport
	withinRound(ctx, plan.rounds.reach, func(roundCtx context.Context) {
		rep = checkHost(roundCtx, run, host, version, checkNotes{messages: cliMessages, lang: lang()})
	})
	var answering hostRunner
	if rep.Reachable {
		answering = run
	}
	var probe hostProbe
	withinRound(ctx, plan.rounds.probe, func(roundCtx context.Context) {
		probe = probeHost(roundCtx, messages, cliMessages, lang(), sshVersion, host, answering, rep.Reachable, store.SessionsOn(name))
	})
	probe.measuredAt = measuredAt
	rep.Notes = append(rep.Notes, probe.notes...)
	host, err = store.UpdateHostAt(name, generation, probe.apply)
	if err != nil {
		return hostReport{}, hostLookupError(store, name, "check", err)
	}
	rep.Sessions, rep.MaxSessions = store.SessionsOn(name), host.MaxSessions
	rep.Load, rep.KeyChanged = host.Load, host.KeyChanged
	rep.Cores, rep.MemoryBytes, rep.MemoryUsed = host.Cores, host.MemoryBytes, host.MemoryUsedBytes
	return rep, nil
}

func (rep *hostReport) RenderText(cliMessages *clitext.Messages, lang i18n.Language) (string, error) {
	return formatHostReport(cliMessages, lang, *rep), nil
}

func formatHostReport(cliMessages *clitext.Messages, lang i18n.Language, rep hostReport) string {
	var body strings.Builder
	fmt.Fprintf(&body, "%s (%s)\n", rep.Host, rep.SSH)
	fmt.Fprintln(&body, hostReportLine(cliMessages, lang, clitext.HostReportSSH, yesNo(cliMessages, lang, rep.Reachable)))
	fmt.Fprintln(&body, hostReportLine(cliMessages, lang, clitext.HostReportHerrscher, rep.herrscherText(cliMessages, lang)))
	fmt.Fprintln(&body, hostReportLine(cliMessages, lang, clitext.HostReportWorkspace, stateText(cliMessages, lang, rep.Workspace)))
	fmt.Fprintln(&body, hostReportLine(cliMessages, lang, clitext.HostReportGit, stateText(cliMessages, lang, rep.Git)))
	fmt.Fprint(&body, hostReportLine(cliMessages, lang, clitext.HostReportResources, resourcesText(cliMessages, lang, rep.Cores, rep.MemoryBytes)))
	for _, n := range rep.Notes {
		fmt.Fprintf(&body, "\n  %s", n)
	}
	return body.String()
}

type runnerOpener func(messages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, sshVersion *runner.SSHVersion, host state.Host) (hostRunner, error)

func provisionRegisteredHost(ctx context.Context, open runnerOpener, messages *clitext.Messages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, sshVersion *runner.SSHVersion, store *state.State, in contracts.Input) (string, error) {
	name := targetHostName(store, in)
	host, ok := store.FindHost(name)
	if !ok {
		return "", unknownHost(store, name, "provision")
	}
	run, err := open(messages, lang, warn, layout, sshVersion, host)
	if err != nil {
		return "", err
	}
	provisioned, err := provisionHost(ctx, messages, cliMessages, lang, run, host, store.SourceDir())
	if err != nil {
		return "", err
	}
	if _, err := store.UpdateHost(name, recordProvisioned(provisioned)); err != nil {
		return "", hostLookupError(store, name, "provision", err)
	}
	return fmt.Sprintf("provisioned %s with herrscher %s (%s/%s)", provisioned.Name, provisioned.Version, provisioned.GOOS, provisioned.GOARCH), nil
}

func recordProvisioned(provisioned state.Host) func(*state.Host) error {
	return func(host *state.Host) error {
		host.Bin, host.Version = provisioned.Bin, provisioned.Version
		host.GOOS, host.GOARCH, host.BinSHA256 = provisioned.GOOS, provisioned.GOARCH, provisioned.BinSHA256
		return nil
	}
}

func forgetHost(store *state.State, in contracts.Input) (string, error) {
	name := targetHostName(store, in)
	if _, ok := store.FindHost(name); !ok {
		return "", unknownHost(store, name, "rm")
	}
	if carried := sessionsOnHost(store, name); len(carried) > 0 {
		return "", &hostCarriesError{Name: name, Sessions: carried}
	}
	host, _ := store.FindHost(name)
	if _, err := store.RemoveHost(name); err != nil {
		return "", err
	}
	if host.KnownHosts != "" {
		obs.LogCleanup(os.Remove(host.KnownHosts))
	}
	return "forgot " + name, nil
}

func sessionsOnHost(store *state.State, name string) []string {
	var carried []string
	sessions := store.SnapshotSessions()
	for index := range sessions {
		if sessions[index].Host == name {
			carried = append(carried, sessions[index].Name)
		}
	}
	return carried
}

func hostNameOf(in contracts.Input) string { return firstOf(in.Get(paramName), in.Rest) }

func targetHostName(store *state.State, in contracts.Input) string {
	if name := hostNameOf(in); name != "" {
		return name
	}
	if hosts := store.SnapshotHosts(); len(hosts) == 1 {
		return hosts[0].Name
	}
	return ""
}

func unknownHost(hostState *state.State, name, verb string) error {
	hosts := hostState.SnapshotHosts()
	known := make([]string, 0, len(hosts))
	for idx := range hosts {
		known = append(known, hosts[idx].Name)
	}
	if name == "" {
		if len(known) == 0 {
			return errHostNoneRegistered
		}
		return &hostNameRequiredError{Verb: verb, Known: strings.Join(known, ", ")}
	}
	return &hostNotFoundError{Name: name, Known: strings.Join(known, ", ")}
}

func sourceVersionOf(ctx context.Context, st *state.State) string {
	src := st.SourceDir()
	if src == "" {
		return ""
	}
	return service.SourceVersion(ctx, src)
}

func yesNo(messages *clitext.Messages, lang i18n.Language, b bool) string {
	if b {
		return presentedWord(messages, lang, clitext.HostYes)
	}
	return presentedWord(messages, lang, clitext.HostNo)
}

func (rep *hostReport) herrscherText(messages *clitext.Messages, lang i18n.Language) string {
	if slices.Contains(rep.Unknown, checkItemHerrscher) {
		return presentedWord(messages, lang, clitext.HostUnknown)
	}
	return orAbsent(messages, lang, rep.Herrscher)
}

func stateText(messages *clitext.Messages, lang i18n.Language, flag *bool) string {
	if flag == nil {
		return presentedWord(messages, lang, clitext.HostUnknown)
	}
	return yesNo(messages, lang, *flag)
}

func orAbsent(messages *clitext.Messages, lang i18n.Language, text string) string {
	if text == "" {
		return presentedWord(messages, lang, clitext.HostAbsent)
	}
	return text
}

func presentedWord(messages *clitext.Messages, lang i18n.Language, key clitext.Key) string {
	return textOrError(messages.Text(lang, key, nil))
}

func hostReportLine(cliMessages *clitext.Messages, lang i18n.Language, key clitext.Key, value string) string {
	return textOrError(cliMessages.Text(lang, key, clitext.Params{clitext.ParamValue: value}))
}
