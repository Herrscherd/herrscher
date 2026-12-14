package host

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
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/discovery"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	addHintName      = "NAME"
	addHintUser      = "USER"
	addHintWorkspace = "PATH_TO_WORKSPACE"
	hostTokenSymbols = ".-_@:"
)

const (
	paramTailnetPort  = "tailnet-port"
	maxTailnetPort    = 65535
	discoverPortFault = "discover.tailnet_port"
)

var errTailnetPort = localized.NewSentinel(clitext.HostFaultTailnetPort, "the tailnet port must be from 1 to 65535")

func hostDiscoverVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource) contracts.Cmd {
	return contracts.New("host", "discover").Reads().
		Help(clitext.CmdHelpHostDiscover).
		ValueParam(paramTailnetPort, clitext.CmdParamDiscoverTailnetPort, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			port, err := tailnetProbePort(messages, input)
			if err != nil {
				return contracts.Result{}, err
			}
			return cli.Data(discoverHosts(ctx, cliMessages, lang, port, input.JSON))
		})
}

func tailnetProbePort(messages *hostMessages, in contracts.Input) (int, error) {
	raw, given := in.Lookup(paramTailnetPort)
	if !given {
		return configuredTailnetPort(messages)
	}
	port, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || port < 1 || port > maxTailnetPort {
		return 0, wrapHost(messages, errTailnetPort, discoverPortFault, map[string]any{valueParam: raw})
	}
	return port, nil
}

func configuredTailnetPort(messages *hostMessages) (int, error) {
	cfg, err := loadHubConfig(messages, "")
	if err != nil {
		return 0, err
	}
	return cfg.DeviceTailscale.Port, nil
}

func discoverHosts(ctx context.Context, cliMessages *clitext.Messages, lang languageSource, tailnetPort int, asJSON bool) (string, error) {
	report := discovery.Discover(ctx, discovery.DefaultSources(sshConfigPath(), tailnetPort))
	if asJSON {
		body, err := json.Marshal(report)
		return string(body), err
	}
	return formatDiscovery(replyText(cliMessages, lang()), report, tailnetPort > 0), nil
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
		})+clitext.DetailOf(translator, localized.CauseError(translator.Text(reasonKey(source.Reason), nil))))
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
	return fmt.Sprintf("herrscher host add %s --ssh %s --workspace %s", shellWord(name), shellWord(target), addHintWorkspace), true
}

func shellWord(text string) string {
	if strings.ContainsAny(text, "[]") {
		return "'" + text + "'"
	}
	return text
}

func isHostToken(text string) bool {
	if before, bracketed, found := strings.Cut(text, "["); found {
		user, hasAt := strings.CutSuffix(before, "@")
		if before != "" && (!hasAt || !isPlainHostName(user)) {
			return false
		}
		return isBracketedIPv6("[" + bracketed)
	}
	return isPlainHostName(text)
}

func isPlainHostName(text string) bool {
	if text == "" || !isASCIIAlphaNumeric(rune(text[0])) {
		return false
	}
	for _, char := range text {
		if !isASCIIAlphaNumeric(char) && !strings.ContainsRune(hostTokenSymbols, char) {
			return false
		}
	}
	return true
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

func isASCIIAlphaNumeric(char rune) bool {
	return char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9'
}
