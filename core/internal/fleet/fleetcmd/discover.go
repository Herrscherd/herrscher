package fleetcmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/discovery"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/shellquote"
)

const (
	addHintName      = "NAME"
	addHintUser      = "USER"
	addHintWorkspace = "PATH_TO_WORKSPACE"
	maxTailnetPort   = 65535
)

func (c commands) discoverRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	port, err := c.tailnetPort(input)
	if err != nil {
		return contracts.Result{}, err
	}
	report := discovery.Discover(ctx, discovery.DefaultSources(sshConfigPath(), port))
	return contracts.DataResult(hostDiscovery{report: report, tailnetProbed: port > 0}), nil
}

func (c commands) tailnetPort(input contracts.Input) (int, error) {
	raw, given := input.Lookup(paramTailnetPort)
	if !given {
		return c.TailnetPort()
	}
	port, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || port < 1 || port > maxTailnetPort {
		return 0, c.Messages.CausedFailure(i18n.English, errTailnetPort, clitext.DiscoverTailnetPort, clitext.Params{clitext.ParamValue: raw})
	}
	return port, nil
}

type hostDiscovery struct {
	report        discovery.Report
	tailnetProbed bool
}

// MarshalJSON returns the report of the discovery.
func (d hostDiscovery) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.report)
}

// RenderText returns each machine found with the command that adds it.
func (d hostDiscovery) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	return formatDiscovery(messages.For(lang), d.report, d.tailnetProbed), nil
}

func sshConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".ssh", "config")
}

func formatDiscovery(translator *clitext.Translator, report discovery.Report, tailnetProbed bool) string {
	var body strings.Builder
	if len(report.Candidates) == 0 {
		body.WriteString(translator.Text(clitext.DiscoverNone, nil))
	} else {
		body.WriteString(translator.Text(clitext.DiscoverIntro, nil))
	}
	for _, candidate := range report.Candidates {
		fmt.Fprintf(&body, "\n%s", translator.Text(clitext.DiscoverCandidate, clitext.Params{
			clitext.ParamName:        candidate.Name,
			clitext.ParamAddress:     candidate.Address,
			clitext.ParamRoute:       candidate.Route.String(),
			clitext.ParamTrust:       trustText(translator, candidate),
			clitext.ParamFingerprint: fingerprintText(translator, candidate.Fingerprint),
		}))
		fmt.Fprintf(&body, "\n  %s", addHint(translator, candidate))
	}
	if !tailnetProbed && discovery.TailnetSupported() {
		fmt.Fprintf(&body, "\n%s", translator.Text(clitext.DiscoverTailnetNotProbed, nil))
	}
	for _, source := range report.Unavailable {
		fmt.Fprintf(&body, "\n%s", translator.Text(clitext.DiscoverSourceUnavailable, clitext.Params{
			clitext.ParamSource: source.Source,
		})+clitext.DetailOf(translator, translator.Text(reasonKey(source.Reason), nil)))
	}
	if report.Dropped > 0 {
		fmt.Fprintf(&body, "\n%s", translator.Text(clitext.DiscoverDropped, clitext.Params{clitext.ParamCount: report.Dropped}))
	}
	return body.String()
}

func trustText(translator *clitext.Translator, candidate discovery.Candidate) string {
	if candidate.DaemonChain {
		return translator.Text(clitext.DiscoverVerified, nil)
	}
	return translator.Text(clitext.DiscoverUnverified, nil)
}

func reasonKey(reason discovery.Reason) clitext.Key {
	switch reason {
	case discovery.ReasonFailed:
		return clitext.DiscoverReasonFailed
	case discovery.ReasonDeadline:
		return clitext.DiscoverReasonDeadline
	case discovery.ReasonCanceled:
		return clitext.DiscoverReasonCanceled
	case discovery.ReasonRefused:
		return clitext.DiscoverReasonRefused
	case discovery.ReasonNotRegular:
		return clitext.DiscoverReasonNotRegular
	case discovery.ReasonTooLarge:
		return clitext.DiscoverReasonTooLarge
	case discovery.ReasonStatus:
		return clitext.DiscoverReasonStatus
	}
	return clitext.DiscoverReasonFailed
}

func addHint(translator *clitext.Translator, candidate discovery.Candidate) string {
	command, ok := addCommand(candidate)
	if !ok {
		return translator.Text(clitext.DiscoverAddUnsafe, nil)
	}
	return translator.Text(clitext.DiscoverAddHint, clitext.Params{clitext.ParamCommand: command})
}

func fingerprintText(translator *clitext.Translator, fingerprint discovery.Fingerprint) string {
	if fingerprint.IsZero() {
		return translator.Text(clitext.DiscoverFingerprintUnknown, nil)
	}
	return translator.Text(clitext.DiscoverFingerprint, clitext.Params{clitext.ParamFingerprint: fingerprint.String()})
}

func addCommand(candidate discovery.Candidate) (string, bool) {
	name := addHintName
	if candidate.Route != discovery.RouteLAN {
		if !isHostToken(candidate.Name) {
			return "", false
		}
		name = candidate.Name
	}
	target := candidate.SSHTarget
	if target == "" {
		if !isHostToken(candidate.Address) {
			return "", false
		}
		target = addHintUser + "@" + candidate.Address
	} else if !isHostToken(target) {
		return "", false
	}
	return fmt.Sprintf("herrscher host add %s --ssh %s --workspace %s", shellquote.Word(name), shellquote.Word(target), addHintWorkspace), true
}

func isHostToken(text string) bool {
	if before, bracketed, found := strings.Cut(text, "["); found {
		user, hasAt := strings.CutSuffix(before, "@")
		if before != "" && (!hasAt || !fleet.PlainName(user)) {
			return false
		}
		return isBracketedIPv6("[" + bracketed)
	}
	return fleet.PlainName(text)
}

func isBracketedIPv6(text string) bool {
	literal, opened := strings.CutPrefix(text, "[")
	literal, closed := strings.CutSuffix(literal, "]")
	if !opened || !closed {
		return false
	}
	address, err := netip.ParseAddr(literal)
	return err == nil && address.Is6() && address.Zone() == ""
}
