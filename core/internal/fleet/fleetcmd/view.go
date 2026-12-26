package fleetcmd

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
)

const bytesPerGiB = 1 << 30

type hostListing struct {
	hosts         []fleet.Host
	running       []int
	local         fleet.LocalMeasures
	localSessions int
	nearImages    bool
}

type hostRecord struct {
	fleet.Host

	Sessions  int  `json:"sessions"`
	Startable bool `json:"startable,omitempty"`
}

type localRecord struct {
	Name            string   `json:"name"`
	Local           bool     `json:"local"`
	Sessions        int      `json:"sessions"`
	Load            *float64 `json:"load,omitempty"`
	Cores           *int     `json:"cores,omitempty"`
	MemoryBytes     *uint64  `json:"memorybytes,omitempty"`
	MemoryUsedBytes *uint64  `json:"memoryusedbytes,omitempty"`
	NearImages      bool     `json:"nearimages,omitempty"`
}

func (l hostListing) MarshalJSON() ([]byte, error) {
	records := make([]any, 0, len(l.hosts)+1)
	records = append(records, localRecord{
		Name:            fleet.Local,
		Local:           true,
		Sessions:        l.localSessions,
		Load:            l.local.Load,
		Cores:           l.local.Cores,
		MemoryBytes:     l.local.MemoryBytes,
		MemoryUsedBytes: l.local.MemoryUsedBytes,
		NearImages:      l.nearImages,
	})
	for index := range l.hosts {
		host := l.hosts[index]
		startable := host.Startable()
		host.StartCommand = nil
		records = append(records, hostRecord{Host: host, Sessions: l.running[index], Startable: startable})
	}
	return json.Marshal(records)
}

func (l hostListing) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	text := messages.For(lang)
	lines := []string{text.Text(clitext.HostLocalRow, nil)}
	for index := range l.hosts {
		lines = append(lines, hostLines(text, &l.hosts[index], l.running[index])...)
	}
	return strings.Join(lines, "\n"), nil
}

func hostLines(text *clitext.Translator, host *fleet.Host, running int) []string {
	var keyState clitext.Key = clitext.HostKeyStatePinned
	if host.KeyChanged != "" {
		keyState = clitext.HostKeyStateBlocked
	}
	return []string{
		text.Text(clitext.HostListRow, clitext.Params{
			clitext.ParamName:      host.Name,
			clitext.ParamSSH:       host.SSH,
			clitext.ParamWorkspace: host.Workspace,
			clitext.ParamVersion:   orAbsent(text, host.Version),
			clitext.ParamGOOS:      host.GOOS,
			clitext.ParamGOARCH:    host.GOARCH,
		}),
		text.Text(clitext.HostListDetail, clitext.Params{
			clitext.ParamKey:      text.Text(keyState, nil),
			clitext.ParamSessions: sessionsLine(text, running, host.MaxSessions),
			clitext.ParamLoad:     loadLine(text, host.Load),
		}),
		"  " + resourcesLine(text, host.Cores, host.MemoryBytes),
	}
}

type reportView struct {
	Host        string       `json:"host"`
	SSH         string       `json:"ssh,omitempty"`
	Reachable   bool         `json:"reachable"`
	Herrscher   string       `json:"herrscher,omitempty"`
	Drift       bool         `json:"drift,omitempty"`
	Workspace   *bool        `json:"workspace,omitempty"`
	Git         *bool        `json:"git,omitempty"`
	Unknown     []fleet.Item `json:"unknown,omitempty"`
	Sessions    int          `json:"sessions"`
	MaxSessions int          `json:"maxSessions,omitempty"`
	Load        *float64     `json:"load,omitempty"`
	Cores       int          `json:"cores,omitempty"`
	MemoryBytes uint64       `json:"memoryBytes,omitempty"`
	MemoryUsed  *uint64      `json:"memoryUsedBytes,omitempty"`
	KeyChanged  string       `json:"keyChanged,omitempty"`
	Notes       []string     `json:"notes,omitempty"`
}

func viewOf(messages *clitext.Messages, lang i18n.Language, report *fleet.Report) *reportView {
	host := &report.Host
	return &reportView{
		Host:        host.Name,
		SSH:         host.SSH,
		Reachable:   report.Reachable,
		Herrscher:   report.Herrscher,
		Drift:       report.Drift,
		Workspace:   report.Workspace,
		Git:         report.Git,
		Unknown:     report.Unknown,
		Sessions:    report.Sessions,
		MaxSessions: host.MaxSessions,
		Load:        host.Load,
		Cores:       host.Cores,
		MemoryBytes: host.MemoryBytes,
		MemoryUsed:  host.MemoryUsedBytes,
		KeyChanged:  host.KeyChanged,
		Notes:       notesOf(messages, lang, report),
	}
}

func notesOf(messages *clitext.Messages, lang i18n.Language, report *fleet.Report) []string {
	notes := make([]string, 0, len(report.Findings))
	for _, finding := range report.Findings {
		notes = append(notes, findingText(messages, lang, finding))
	}
	text := messages.For(lang)
	return append(notes, sessionsLine(text, report.Sessions, report.Host.MaxSessions), loadLine(text, report.Load))
}

func findingText(messages *clitext.Messages, lang i18n.Language, finding fleet.Finding) string {
	if finding.Key != "" {
		return messages.CausedText(lang, finding.Cause, finding.Key, finding.Params)
	}
	if text, translated := messages.ErrorText(lang, finding.Cause); translated {
		return text
	}
	return finding.Cause.Error()
}

func (v *reportView) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	text := messages.For(lang)
	line := func(key clitext.Key, value string) string {
		return text.Text(key, clitext.Params{clitext.ParamValue: value})
	}
	lines := []string{
		fmt.Sprintf("%s (%s)", v.Host, v.SSH),
		line(clitext.HostReportSSH, yesNo(text, v.Reachable)),
		line(clitext.HostReportHerrscher, v.herrscher(text)),
		line(clitext.HostReportWorkspace, observed(text, v.Workspace)),
		line(clitext.HostReportGit, observed(text, v.Git)),
		line(clitext.HostReportResources, resourcesLine(text, v.Cores, v.MemoryBytes)),
	}
	for _, note := range v.Notes {
		lines = append(lines, "  "+note)
	}
	return strings.Join(lines, "\n"), nil
}

func (v *reportView) herrscher(text *clitext.Translator) string {
	if slices.Contains(v.Unknown, fleet.ItemHerrscher) {
		return text.Text(clitext.HostUnknown, nil)
	}
	return orAbsent(text, v.Herrscher)
}

func observed(text *clitext.Translator, flag *bool) string {
	if flag == nil {
		return text.Text(clitext.HostUnknown, nil)
	}
	return yesNo(text, *flag)
}

func yesNo(text *clitext.Translator, flag bool) string {
	if flag {
		return text.Text(clitext.HostYes, nil)
	}
	return text.Text(clitext.HostNo, nil)
}

func orAbsent(text *clitext.Translator, value string) string {
	if value == "" {
		return text.Text(clitext.HostAbsent, nil)
	}
	return value
}

func presentedKey(messages *clitext.Messages, lang i18n.Language, name string, key runner.HostKey) string {
	return messages.For(lang).Text(clitext.HostKeyPresented, clitext.Params{clitext.ParamHost: name, clitext.ParamFingerprint: key.Fingerprint})
}

func sessionsLine(text *clitext.Translator, running, limit int) string {
	most := strconv.Itoa(limit)
	if limit == 0 {
		most = text.Text(clitext.HostSessionsUnlimited, nil)
	}
	return text.Text(clitext.HostSessionsLine, clitext.Params{clitext.ParamSessions: running, clitext.ParamMax: most})
}

func resourcesLine(text *clitext.Translator, cores int, memoryBytes uint64) string {
	if cores == 0 {
		return text.Text(clitext.HostResourcesUnknown, nil)
	}
	return text.Text(clitext.HostResourcesLine, clitext.Params{
		clitext.ParamCores:  strconv.Itoa(cores),
		clitext.ParamMemory: fmt.Sprintf("%.1f", float64(memoryBytes)/bytesPerGiB),
	})
}

func loadLine(text *clitext.Translator, load *float64) string {
	if load == nil {
		return text.Text(clitext.HostLoadUnknown, nil)
	}
	return text.Text(clitext.HostLoadLine, clitext.Params{clitext.ParamLoad: fmt.Sprintf("%.2f", *load)})
}
