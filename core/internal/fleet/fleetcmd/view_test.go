package fleetcmd

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

const memoryOfTheHost = 8 << 30

func measured() fleet.Host {
	host := provisioned()
	host.HostKey, host.Cores, host.MemoryBytes, host.MaxSessions = pinnedKey, 4, memoryOfTheHost, 3
	return host
}

func requireLines(t *testing.T, text string, wanted ...string) {
	t.Helper()
	lines := strings.Split(text, "\n")
	for _, want := range wanted {
		if !slices.ContainsFunc(lines, func(line string) bool { return strings.TrimSpace(line) == want }) {
			t.Errorf("the answer lacks the line %q:\n%s", want, text)
		}
	}
}

func said(lang i18n.Language, key clitext.Key, params clitext.Params) string {
	return strings.TrimSpace(clitext.NewMessages().For(lang).Text(key, params))
}

func TestListNamesThisMachineWithoutAnyRecord(t *testing.T) {
	requireLines(t, newRig(t, link{run: obeying}).must(t, "list", nil), said(i18n.English, clitext.HostLocalRow, nil))
}

func TestListShowsTheMeasuresOfAHost(t *testing.T) {
	text := newRig(t, link{run: obeying}, measured(), openHost("build2")).must(t, "list", nil)
	requireLines(t, text, "4 CPU, 8.0 GiB RAM", "CPU and RAM not measured")
}

func TestListTellsAPinnedHostFromABlockedOne(t *testing.T) {
	blocked := measured()
	blocked.KeyChanged = "SHA256:other"
	for want, host := range map[clitext.Key]fleet.Host{clitext.HostKeyStatePinned: measured(), clitext.HostKeyStateBlocked: blocked} {
		text := newRig(t, link{run: obeying}, host).must(t, "list", nil)
		if state := said(i18n.English, want, nil); !strings.Contains(text, state) {
			t.Errorf("the list must say %q:\n%s", state, text)
		}
	}
}

func TestListAsJSONCarriesTheRecords(t *testing.T) {
	var hosts []fleet.Host
	newRig(t, link{run: obeying}, measured()).json(t, "list", nil, &hosts)
	if len(hosts) != 1 || hosts[0].Name != hostName || hosts[0].Cores != 4 || hosts[0].MemoryBytes != memoryOfTheHost {
		t.Fatalf("the list must carry the record of the host, got %+v", hosts)
	}
}

func rendered(t *testing.T, lang i18n.Language, report *fleet.Report) string {
	t.Helper()
	messages := clitext.NewMessages()
	text, err := viewOf(messages, lang, report).RenderText(messages, lang)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func valued(lang i18n.Language, key, value clitext.Key) string {
	return said(lang, key, clitext.Params{clitext.ParamValue: said(lang, value, nil)})
}

func TestAReportTellsWhatIsUnknownFromWhatIsAbsent(t *testing.T) {
	unanswered := fleet.Report{Host: measured(), Reachable: true, Unknown: []fleet.Item{fleet.ItemHerrscher, fleet.ItemWorkspace, fleet.ItemGit}}
	refused := fleet.Report{Host: measured(), Reachable: true, Workspace: new(false), Git: new(true)}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		requireLines(t, rendered(t, lang, &unanswered),
			valued(lang, clitext.HostReportHerrscher, clitext.HostUnknown),
			valued(lang, clitext.HostReportWorkspace, clitext.HostUnknown),
			valued(lang, clitext.HostReportGit, clitext.HostUnknown))
		requireLines(t, rendered(t, lang, &refused),
			valued(lang, clitext.HostReportHerrscher, clitext.HostAbsent),
			valued(lang, clitext.HostReportWorkspace, clitext.HostNo),
			valued(lang, clitext.HostReportGit, clitext.HostYes))
	}
}

func TestAReportAsJSONLeavesTheUnknownUnanswered(t *testing.T) {
	report := fleet.Report{Host: measured(), Reachable: true, Unknown: []fleet.Item{fleet.ItemHerrscher, fleet.ItemWorkspace, fleet.ItemGit}}
	body, err := json.Marshal(viewOf(clitext.NewMessages(), i18n.English, &report))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"herrscher", "workspace", "git"} {
		if value, answered := fields[field]; answered {
			t.Errorf("%s is unknown, it must be left out, got %v", field, value)
		}
	}
	if !strings.Contains(string(body), `"unknown":["herrscher","workspace","git"]`) {
		t.Errorf("the unknown items must be listed: %s", body)
	}
}

func TestAFindingPastItsDelaySaysSoInBothLanguages(t *testing.T) {
	finding := fleet.Finding{Key: clitext.HostCheckWorkspaceTimeout, Cause: fleet.ErrTimedOut}
	for lang, want := range map[i18n.Language]string{
		i18n.English: "the workspace check did not answer: timed out",
		i18n.French:  said(i18n.French, clitext.HostCheckWorkspaceTimeout, nil) + " : délai dépassé",
	} {
		if text := findingText(clitext.NewMessages(), lang, finding); text != want {
			t.Errorf("the finding reads %q, want %q", text, want)
		}
	}
}

func TestCheckReportsWhatTheHostAnswers(t *testing.T) {
	text := newRig(t, link{run: obeying}, measured()).must(t, verbCheck, named())
	requireLines(t, text,
		hostName+" ("+hostTarget+")",
		valued(i18n.English, clitext.HostReportSSH, clitext.HostYes),
		valued(i18n.English, clitext.HostReportWorkspace, clitext.HostYes),
		"- hardware: 4 CPU, 8.0 GiB RAM")
}
