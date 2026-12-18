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
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/service"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

func addHostCommands(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, hostState *state.State, layout RuntimeLayout) error {
	{
		var verbs cli.Declared
		verbs.Add(hostAddVerb(messages, cliMessages, lang, warn, hostState, layout))
		verbs.Add(hostListVerb(cliMessages, lang, hostState))
		verbs.Add(hostCheckVerb(messages, cliMessages, lang, warn, hostState, layout))
		verbs.Add(hostProvisionVerb(messages, cliMessages, lang, warn, hostState, layout))
		verbs.Add(hostTrustVerb(messages, cliMessages, lang, hostState))
		verbs.Add(hostSetVerb(cliMessages, lang, hostState))
		verbs.Add(hostRmVerb(hostState))
		verbs.Add(hostDiscoverVerb(messages, cliMessages, lang))
		return verbs.AddTo(reg)
	}
}

func hostAddVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, layout RuntimeLayout) (contracts.Cmd, error) {
	return contracts.New("host", "add").Access("host", contracts.LevelAdmin).
		Help(clitext.CmdHelpHostAdd).
		ValueParam(paramName, clitext.CmdParamHostAddName, false).
		Param("ssh", clitext.CmdParamHostAddSSH, true).
		Param("workspace", clitext.CmdParamHostAddWorkspace, true).
		ValueParam(paramHostKey, clitext.CmdParamHostAddHostKey, false).
		ValueParam(paramAllowProject, clitext.CmdParamHostAddProjects, false).
		Param(paramAllowAll, clitext.CmdParamHostAddAllowAll, false).
		ValueParam(paramMaxSessions, clitext.CmdParamHostAddMax, false).
		ValueParam(paramWhenFull, clitext.CmdParamHostAddWhenFull, false).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(addHost(ctx, messages, cliMessages, lang, warn, layout, store, in))
		})
}

func addHost(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, hostState *state.State, input contracts.Input) (string, error) {
	host := state.Host{
		Name:      hostNameOf(input),
		SSH:       strings.TrimSpace(input.Get("ssh")),
		Workspace: strings.TrimSpace(input.Get("workspace")),
	}
	if err := checkNewHost(hostState, host); err != nil {
		return "", err
	}
	if !projectsDeclared(input) {
		return "", errProjectsRequired
	}
	if err := applySettings(&host, input); err != nil {
		return "", err
	}
	key, err := runner.ScanHostKey(ctx, host.SSH, messages.sshVersion)
	if err != nil {
		return "", err
	}
	if strengthErr := runner.CheckHostKeyStrength(ctx, key); strengthErr != nil {
		return "", strengthErr
	}
	given := strings.TrimSpace(input.Get(paramHostKey))
	if given == "" {
		return presentedKey(cliMessages, lang(), host.Name, key), nil
	}
	if keyErr := checkGivenKey(given, key); keyErr != nil {
		return "", keyErr
	}
	final := hostState.KnownHostsFile(host.Name)
	staged, err := runner.StagePinHostKey(final, key)
	if err != nil {
		return "", err
	}
	host.HostKey, host.KnownHosts = key.Fingerprint, staged.Path()
	run, err := runnerFor(messages, lang, warn, layout, host)
	if err != nil {
		staged.Abort()
		return "", err
	}
	provisioned, err := provisionHost(ctx, messages, cliMessages, lang, run, host, hostState.SourceDir())
	if err != nil {
		staged.Abort()
		return "", err
	}
	provisioned.KnownHosts = final
	if err := commitHost(hostState, provisioned, staged); err != nil {
		return "", err
	}
	return fmt.Sprintf("registered %s (%s, %s/%s, herrscher %s)", provisioned.Name, provisioned.SSH, provisioned.GOOS, provisioned.GOARCH, provisioned.Version), nil
}

func commitHost(store *state.State, host state.Host, staged *atomicfile.Staged) error {
	defer staged.Abort()
	if err := store.AddHost(host); err != nil {
		return err
	}
	if err := staged.Commit(); err != nil {
		if _, removeErr := store.RemoveHost(host.Name); removeErr != nil {
			return errors.Join(err, removeErr)
		}
		return err
	}
	return nil
}

func checkNewHost(hostState *state.State, host state.Host) error {
	if host.Name == "" {
		return errHostNameMissing
	}
	if host.Name == state.LocalHost {
		return errLocalHostReserved
	}
	if host.SSH == "" {
		return &hostNeedsSSHError{Name: host.Name}
	}
	if !strings.HasPrefix(host.Workspace, "/") {
		return &hostWorkspaceError{Name: host.Name, Workspace: host.Workspace}
	}
	if _, exists := hostState.FindHost(host.Name); exists {
		return &hostExistsError{Name: host.Name}
	}
	return nil
}

func hostListVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.Cmd, error) {
	return contracts.New("host", "list").Reads().
		Help(clitext.CmdHelpHostList).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(listHosts(cliMessages, lang(), store, in.JSON))
		})
}

func listHosts(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, asJSON bool) (string, error) {
	hosts := store.SnapshotHosts()
	sort.Slice(hosts, func(i, j int) bool { return hosts[i].Name < hosts[j].Name })
	if asJSON {
		body, err := json.Marshal(hosts)
		return string(body), err
	}
	var body strings.Builder
	fmt.Fprintln(&body, textOrError(cliMessages.Text(lang, clitext.HostLocalRow, nil)))
	for idx := range hosts {
		host := &hosts[idx]
		fmt.Fprintln(&body, textOrError(cliMessages.Text(lang, clitext.HostListRow, clitext.Params{clitext.ParamName: host.Name, clitext.ParamSSH: host.SSH, clitext.ParamWorkspace: host.Workspace, clitext.ParamVersion: orAbsent(cliMessages, lang, host.Version), clitext.ParamGOOS: host.GOOS, clitext.ParamGOARCH: host.GOARCH})))
		fmt.Fprintf(&body, "%s\n", hostKeyLine(cliMessages, lang, *host, store.SessionsOn(host.Name)))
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
	open         runnerOpener
	rounds       checkRounds
	incarnations *hostIncarnations
}

func defaultCheckRounds() checkRounds {
	return checkRounds{version: hostCheckRoundLimit, reach: hostCheckReachLimit, probe: hostCheckRoundLimit}
}

func hostCheckVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, layout RuntimeLayout) (contracts.Cmd, error) {
	plan := checkPlan{open: runnerFor, rounds: defaultCheckRounds(), incarnations: watchHostIncarnations(store)}
	return contracts.New("host", "check").Reads().Bound(hostCheckLimit).
		Help(clitext.CmdHelpHostCheck).
		ValueParam(paramName, clitext.CmdParamHostCheckName, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(checkRegisteredHost(ctx, plan, messages, cliMessages, lang, warn, layout, store, input))
		})
}

func withinRound(ctx context.Context, round time.Duration, step func(context.Context)) {
	ctx, cancel := context.WithTimeout(ctx, round)
	defer cancel()
	step(ctx)
}

func checkRegisteredHost(ctx context.Context, plan checkPlan, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, store *state.State, input contracts.Input) (string, error) {
	name := targetHostName(store, input)
	generation := plan.incarnations.of(name)
	host, ok := store.FindHost(name)
	if !ok {
		return "", unknownHost(store, name, "check")
	}
	run, err := plan.open(messages, lang, warn, layout, host)
	if err != nil {
		return "", err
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
		probe = probeHost(roundCtx, messages, cliMessages, lang(), host, answering, rep.Reachable, store.SessionsOn(name))
	})
	probe.measuredAt = measuredAt
	rep.Notes = append(rep.Notes, probe.notes...)
	host, err = store.UpdateHost(name, plan.incarnations.guard(name, generation, probe.apply))
	if err != nil {
		if plan.incarnations.replaced(name, generation) {
			return "", errHostReplaced
		}
		return "", hostLookupError(store, name, "check", err)
	}
	rep.Sessions, rep.MaxSessions = store.SessionsOn(name), host.MaxSessions
	rep.Load, rep.KeyChanged = host.Load, host.KeyChanged
	rep.Cores, rep.MemoryBytes, rep.MemoryUsed = host.Cores, host.MemoryBytes, host.MemoryUsedBytes
	if input.JSON {
		b, err := json.Marshal(rep)
		return string(b), err
	}
	return formatHostReport(cliMessages, lang(), rep), nil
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

type runnerOpener func(messages *hostMessages, lang languageSource, warn io.Writer, layout RuntimeLayout, host state.Host) (hostRunner, error)

func hostProvisionVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, layout RuntimeLayout) (contracts.Cmd, error) {
	return provisionVerb(provisionLimit, runnerFor, messages, cliMessages, lang, warn, store, layout)
}

func provisionVerb(limit time.Duration, open runnerOpener, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, layout RuntimeLayout) (contracts.Cmd, error) {
	return contracts.New("host", "provision").Bound(limit).Access("host", contracts.LevelAdmin).
		Help(clitext.CmdHelpHostProvision).
		ValueParam(paramName, clitext.CmdParamHostCheckName, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			ctx, cancel := context.WithTimeout(ctx, limit)
			defer cancel()
			text, err := provisionRegisteredHost(ctx, open, messages, cliMessages, lang, warn, layout, store, input)
			if errors.Is(err, context.DeadlineExceeded) {
				err = wrapHost(messages, err, msgProvisionDeadline, map[string]any{limitParam: limit.String()})
			}
			return cli.Data(text, err)
		})
}

func provisionRegisteredHost(ctx context.Context, open runnerOpener, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, store *state.State, in contracts.Input) (string, error) {
	name := targetHostName(store, in)
	host, ok := store.FindHost(name)
	if !ok {
		return "", unknownHost(store, name, "provision")
	}
	run, err := open(messages, lang, warn, layout, host)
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

func hostRmVerb(store *state.State) (contracts.Cmd, error) {
	return contracts.New("host", "rm").Access("host", contracts.LevelAdmin).
		Help(clitext.CmdHelpHostRm).
		ValueParam(paramName, clitext.CmdParamHostCheckName, false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(forgetHost(store, in))
		})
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
		logCleanup(os.Remove(host.KnownHosts))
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
