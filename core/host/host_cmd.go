package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/service"
)

func addHostCommands(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, hostState *state.State, layout RuntimeLayout) error {
	return addVerbs(
		reg,
		hostAddVerb(messages, cliMessages, lang, warn, hostState, layout),
		hostListVerb(cliMessages, lang, hostState),
		hostCheckVerb(messages, cliMessages, lang, warn, hostState, layout),
		hostProvisionVerb(messages, cliMessages, lang, warn, hostState, layout),
		hostTrustVerb(messages, cliMessages, lang, hostState),
		hostSetVerb(cliMessages, lang, hostState),
		hostRmVerb(hostState),
		hostDiscoverVerb(messages, cliMessages, lang),
	)
}

func hostAddVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, layout RuntimeLayout) contracts.Cmd {
	return contracts.New("host", "add").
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
	host.HostKey, host.KnownHosts = key.Fingerprint, staged
	run, err := runnerFor(messages, lang, warn, layout, host)
	if err != nil {
		runner.DiscardPin(staged)
		return "", err
	}
	provisioned, err := provisionHost(ctx, messages, cliMessages, lang, run, host, hostState.SourceDir())
	if err != nil {
		runner.DiscardPin(staged)
		return "", err
	}
	provisioned.KnownHosts = final
	if err := commitHost(hostState, provisioned, staged); err != nil {
		return "", err
	}
	return fmt.Sprintf("registered %s (%s, %s/%s, herrscher %s)", provisioned.Name, provisioned.SSH, provisioned.GOOS, provisioned.GOARCH, provisioned.Version), nil
}

func commitHost(store *state.State, host state.Host, staged string) error {
	defer runner.DiscardPin(staged)
	if err := store.AddHost(host); err != nil {
		return err
	}
	if err := runner.CommitPin(staged, host.KnownHosts); err != nil {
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

func hostListVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New("host", "list").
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
		if projectsUnset(*host) {
			fmt.Fprintf(&body, "  %s\n", projectsUnsetText(cliMessages, lang, host.Name))
		}
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

func hostCheckVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, layout RuntimeLayout) contracts.Cmd {
	return contracts.New("host", "check").Reads().
		Help(clitext.CmdHelpHostCheck).
		ValueParam(paramName, clitext.CmdParamHostCheckName, false).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(checkRegisteredHost(ctx, messages, cliMessages, lang, warn, layout, store, in))
		})
}

func checkRegisteredHost(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, store *state.State, input contracts.Input) (string, error) {
	name := targetHostName(store, input)
	host, ok := store.FindHost(name)
	if !ok {
		return "", unknownHost(store, name, "check")
	}
	run, err := runnerFor(messages, lang, warn, layout, host)
	if err != nil {
		return "", err
	}
	rep := checkHost(ctx, run, host, sourceVersionOf(ctx, store), checkNotes{messages: cliMessages, lang: lang()})
	var answering hostRunner
	if rep.Reachable {
		answering = run
	}
	probe := probeHost(ctx, messages, cliMessages, lang(), host, answering, store.SessionsOn(name))
	rep.Notes = append(rep.Notes, probe.notes...)
	host, err = store.UpdateHost(name, probe.apply)
	if err != nil {
		return "", hostLookupError(store, name, "check", err)
	}
	rep.Sessions, rep.MaxSessions = store.SessionsOn(name), host.MaxSessions
	rep.Load, rep.KeyChanged = host.Load, host.KeyChanged
	rep.Cores, rep.MemoryBytes = host.Cores, host.MemoryBytes
	if projectsUnset(host) {
		rep.Notes = append(rep.Notes, projectsUnsetText(cliMessages, lang(), name))
	}
	if input.JSON {
		b, err := json.Marshal(rep)
		return string(b), err
	}
	return formatHostReport(cliMessages, lang(), rep), nil
}

func projectsUnset(host state.Host) bool {
	return len(host.Projects) == 0 && !host.AllProjects
}

func projectsUnsetText(cliMessages *clitext.Messages, lang i18n.Language, name string) string {
	return textOrError(cliMessages.Text(lang, clitext.HostProjectsUnset, clitext.Params{clitext.ParamHost: name}))
}

func formatHostReport(cliMessages *clitext.Messages, lang i18n.Language, rep hostReport) string {
	var body strings.Builder
	fmt.Fprintf(&body, "%s (%s)\n", rep.Host, rep.SSH)
	fmt.Fprintln(&body, hostReportLine(cliMessages, lang, clitext.HostReportSSH, yesNo(cliMessages, lang, rep.Reachable)))
	fmt.Fprintln(&body, hostReportLine(cliMessages, lang, clitext.HostReportHerrscher, orAbsent(cliMessages, lang, rep.Herrscher)))
	fmt.Fprintln(&body, hostReportLine(cliMessages, lang, clitext.HostReportWorkspace, yesNo(cliMessages, lang, rep.Workspace)))
	fmt.Fprintln(&body, hostReportLine(cliMessages, lang, clitext.HostReportGit, yesNo(cliMessages, lang, rep.Git)))
	fmt.Fprint(&body, hostReportLine(cliMessages, lang, clitext.HostReportResources, resourcesText(cliMessages, lang, rep.Cores, rep.MemoryBytes)))
	for _, n := range rep.Notes {
		fmt.Fprintf(&body, "\n  %s", n)
	}
	return body.String()
}

func hostProvisionVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, layout RuntimeLayout) contracts.Cmd {
	return contracts.New("host", "provision").
		Help(clitext.CmdHelpHostProvision).
		ValueParam(paramName, clitext.CmdParamHostProvisionName, false).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(provisionRegisteredHost(ctx, messages, cliMessages, lang, warn, layout, store, in))
		})
}

func provisionRegisteredHost(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, store *state.State, in contracts.Input) (string, error) {
	name := targetHostName(store, in)
	host, ok := store.FindHost(name)
	if !ok {
		return "", unknownHost(store, name, "provision")
	}
	run, err := runnerFor(messages, lang, warn, layout, host)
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

func hostRmVerb(store *state.State) contracts.Cmd {
	return contracts.New("host", "rm").
		Help(clitext.CmdHelpHostRm).
		ValueParam(paramName, clitext.CmdParamHostRmName, false).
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
