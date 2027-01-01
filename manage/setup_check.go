package manage

import (
	"context"
	"fmt"
	"os"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
)

const setupCheckVerb = "check"

// SectionCheck is the state of one section of the setup, as the hub screen shows it.
type SectionCheck struct {
	Section string                `json:"section"`
	Tone    terminalcmd.SetupTone `json:"tone"`
	State   string                `json:"state"`
}

// SetupReport is every section of the setup and whether one of them needs fixing.
type SetupReport struct {
	Sections []SectionCheck `json:"sections"`
}

// Broken reports whether a section is red, the state that stops the daemon from serving it.
func (r SetupReport) Broken() bool {
	for _, section := range r.Sections {
		if section.Tone == terminalcmd.SetupToneBad {
			return true
		}
	}
	return false
}

// Text renders the report one section per line.
func (r SetupReport) Text() string {
	var out strings.Builder
	for _, section := range r.Sections {
		fmt.Fprintf(&out, "%s\t%s\t%s\n", section.Tone, section.Section, section.State)
	}
	return strings.TrimRight(out.String(), "\n")
}

// CheckSetup reads the settings the way `herrscher setup` does and reports each section,
// running the account checks too when probe is set. It writes nothing and opens no sign-in.
func CheckSetup(ctx context.Context, messages *clitext.Messages, probe bool) SetupReport {
	deps := liveDeps(messages, availableModules(), "")
	_, statErr := os.Stat(deps.envPath)
	model := newSetupModel(messages, deps, setupStart{ctx: ctx, getenv: envx.Getenv, screen: screenHub, envExists: statErr == nil})
	model.readForgeStatus(ctx)
	if probe {
		model.probeQuietly(ctx)
	}
	var report SetupReport
	for _, section := range model.sections() {
		report.Sections = append(report.Sections, SectionCheck{Section: section.name, Tone: toneWord(section.tone), State: section.state})
	}
	if section, troubled := configCheck(messages, config.DefaultPath()); troubled {
		report.Sections = append(report.Sections, section)
	}
	return report
}

func configCheck(messages *clitext.Messages, path string) (SectionCheck, bool) {
	section := SectionCheck{Section: msg(messages, clitext.SetupSectionConfig, nil)}
	cfg, err := config.Load(path)
	if err != nil {
		section.Tone, section.State = terminalcmd.SetupToneBad, msgCaused(messages, clitext.SetupConfigUnreadable, nil, err)
		return section, true
	}
	if len(cfg.Ignored) == 0 {
		return SectionCheck{}, false
	}
	values := make([]string, 0, len(cfg.Ignored))
	for _, ignored := range cfg.Ignored {
		values = append(values, msgCaused(messages, clitext.HealthConfigIgnored, clitext.Params{
			clitext.ParamName:  ignored.Key,
			clitext.ParamValue: ignored.Shown(),
			clitext.ParamMode:  msg(messages, clitext.ConfigFallbackKey(ignored.Fallback.String()), nil),
		}, ignored.Reason))
	}
	section.Tone, section.State = terminalcmd.SetupToneWarning, strings.Join(values, "; ")
	return section, true
}

func toneWord(tone lineTone) terminalcmd.SetupTone {
	switch tone {
	case toneOK:
		return terminalcmd.SetupToneOK
	case toneWarn:
		return terminalcmd.SetupToneWarning
	case toneBad:
		return terminalcmd.SetupToneBad
	case toneText, toneDim, toneBold, toneGroup, toneInfo:
	}
	return terminalcmd.SetupToneOff
}

func (model *setupModel) readForgeStatus(ctx context.Context) {
	link := model.deps.forge
	if link == nil {
		return
	}
	bounded, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	status, err := link.status(bounded)
	model.forgeStatusDone(forgeStatusMsg{status: status, err: err})
}

func (model *setupModel) probeQuietly(ctx context.Context) {
	for _, mod := range model.available.configurable() {
		if model.checksUnattended(mod) {
			model.probes[mod.Path] = model.deps.prober.ask(ctx, model.probeRequest(mod))
		}
	}
}

func (model *setupModel) checksUnattended(mod *setupModule) bool {
	mode := model.mode(mod)
	return model.modules.has(mod) && mode.Check.Run != nil && mode.Check.Background && !model.lacksRequired(mod)
}

// SetupCheck runs the setup check and returns its report with the exit code.
func SetupCheck(ctx context.Context, messages *clitext.Messages, input command.Input) (contracts.Result, int) {
	report := CheckSetup(ctx, messages, input.Bool(terminalcmd.ProbeParam))
	code := 0
	if report.Broken() {
		code = 1
	}
	return cli.Rendered(report, func(*clitext.Messages, i18n.Language) (string, error) {
		return report.Text(), nil
	}), code
}
