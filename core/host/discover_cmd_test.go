package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/discovery"
)

func hostileNetworkNames() []string {
	return []string{
		"x`id`", "$(id)", "a;id", "a|id", "a&id", "a id", "a'b", "-oProxyCommand=id", "a\x1b]0;pwn\x07",
		"a[1]", "[", "[-x", "a[", "]", "x]", "[::1", "[1.2.3.4]", "[fe80::1%eth0]", "[::1]x", "u@[::1]@x",
	}
}

func TestTheDiscoveryProposesAnAddCommandForEachCandidate(t *testing.T) {
	report := discovery.Report{Candidates: []discovery.Candidate{
		{Name: "build1", Address: "build1", Route: discovery.RouteSSH, SSHTarget: "build1"},
		{Name: "herrscher-0123456789abcdef", Address: "192.0.2.10", Route: discovery.RouteLAN, Fingerprint: mustParseFingerprint(t)},
	}}
	text := formatDiscovery(replyText(clitext.NewMessages(), i18n.English), report, true)

	for _, want := range []string{
		"nothing is written",
		"build1 at build1, route ssh, unverified, fingerprint unknown",
		"add it with: herrscher host add build1 --ssh build1 --workspace PATH_TO_WORKSPACE",
		"herrscher-0123456789abcdef at 192.0.2.10, route lan, unverified, fingerprint 0123456789abcdef",
		"add it with: herrscher host add NAME --ssh USER@192.0.2.10 --workspace PATH_TO_WORKSPACE",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("reply lacks %q:\n%s", want, text)
		}
	}
}

func TestAnEmptyDiscoveryReportsNothingFoundAndUnavailableSources(t *testing.T) {
	report := discovery.Report{Unavailable: []discovery.Unavailable{{Source: "dns-sd", Reason: discovery.ReasonDeadline}}}
	text := formatDiscovery(replyText(clitext.NewMessages(), i18n.French), report, true)
	for _, want := range []string{"aucun hôte trouvé", "source dns-sd indisponible, ses hôtes ne sont pas listés : pas de réponse avant le délai"} {
		if !strings.Contains(text, want) {
			t.Errorf("reply lacks %q:\n%s", want, text)
		}
	}
}

func mustParseFingerprint(t *testing.T) discovery.Fingerprint {
	t.Helper()
	fingerprint, err := discovery.ParseFingerprint("0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	return fingerprint
}

func TestTheAddCommandRefusesANetworkNameThatIsNotAPlainHostName(t *testing.T) {
	for _, hostile := range hostileNetworkNames() {
		sshAlias := discovery.Candidate{Name: hostile, Address: "build1", Route: discovery.RouteSSH, SSHTarget: hostile}
		if command, ok := addCommand(sshAlias); ok {
			t.Errorf("ssh alias %q proposed %q", hostile, command)
		}
		tailnetPeer := discovery.Candidate{Name: hostile, Address: "build1.tailnet.example.ts.net", Route: discovery.RouteTailnet}
		if command, ok := addCommand(tailnetPeer); ok {
			t.Errorf("tailnet name %q proposed %q", hostile, command)
		}
		lanPeer := discovery.Candidate{Name: hostile, Address: hostile, Route: discovery.RouteLAN}
		if command, ok := addCommand(lanPeer); ok {
			t.Errorf("lan address %q proposed %q", hostile, command)
		}
	}
}

func TestTheAddCommandKeepsPlainHostNames(t *testing.T) {
	candidate := discovery.Candidate{Name: "build-1.example_net", Address: "fd7a:115c::1", Route: discovery.RouteSSH, SSHTarget: "build-1.example_net"}
	command, ok := addCommand(candidate)
	if !ok || command != "herrscher host add build-1.example_net --ssh build-1.example_net --workspace PATH_TO_WORKSPACE" {
		t.Fatalf("got %q, ok %v", command, ok)
	}
}

func TestAHostileSSHAliasNeverPutsAControlOnTheTerminal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte("Host a\x1b]0;pwn\x07\n    HostName b\x1b[2J.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	report := discovery.Discover(context.Background(), []discovery.Source{discovery.SSHConfig{Path: path}})
	text := formatDiscovery(replyText(clitext.NewMessages(), i18n.English), report, true)
	if strings.ContainsAny(text, "\x1b\x07") {
		t.Fatalf("a control reached the terminal:\n%q", text)
	}
	if strings.Contains(text, "herrscher host add a") {
		t.Fatalf("a hostile alias was proposed as a command:\n%s", text)
	}
}

func TestTheHostTokenAcceptsPlainNamesAndWholeIPv6Literals(t *testing.T) {
	for _, token := range []string{"build1", "build-1.example_net", "fd7a:115c::1", "[::1]", "user@[::1]", "user@build1"} {
		if !isHostToken(token) {
			t.Errorf("%q is a host token", token)
		}
	}
	for _, token := range []string{"a[1]", "[", "[-x", "[1.2.3.4]", "[::1", "::1]", "[fe80::1%eth0]", "a]", "@[::1]", "-x", "[::1]x", "a[::1]", "[]", "user@-x[::1]"} {
		if isHostToken(token) {
			t.Errorf("%q is not a host token", token)
		}
	}
}

func TestTheDiscoveryReportsTheCandidatesDroppedBeyondTheLimit(t *testing.T) {
	report := discovery.Report{Dropped: 44}
	text := formatDiscovery(replyText(clitext.NewMessages(), i18n.English), report, true)
	if !strings.Contains(text, "44 more candidates ignored") {
		t.Fatalf("the dropped count is not reported:\n%s", text)
	}
}

func TestAnUnavailableSourceSaysWhy(t *testing.T) {
	report := discovery.Report{Unavailable: []discovery.Unavailable{
		{Source: "ssh-config", Reason: discovery.ReasonNotRegular},
		{Source: "tailscale", Reason: discovery.ReasonRefused},
		{Source: "dns-sd", Reason: discovery.ReasonDeadline},
	}}
	text := formatDiscovery(replyText(clitext.NewMessages(), i18n.English), report, true)
	for _, want := range []string{
		"source ssh-config unavailable, its hosts are not listed: not a regular file",
		"source tailscale unavailable, its hosts are not listed: connection refused, the daemon may have stopped",
		"source dns-sd unavailable, its hosts are not listed: no answer before the deadline",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("reply lacks %q:\n%s", want, text)
		}
	}
}

func TestEveryReasonHasAReplyInBothLanguages(t *testing.T) {
	messages := clitext.NewMessages()
	for _, reason := range []discovery.Reason{
		discovery.ReasonFailed, discovery.ReasonDeadline, discovery.ReasonCanceled, discovery.ReasonRefused,
		discovery.ReasonNotRegular, discovery.ReasonTooLarge, discovery.ReasonStatus,
	} {
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			text := replyText(messages, lang).Text(reasonKey(reason), nil)
			if text == "" || text == string(reasonKey(reason)) {
				t.Errorf("reason %v has no reply in %v: %q", reason, lang, text)
			}
		}
	}
}

func TestTheAddCommandQuotesBracketedTargetsForTheShell(t *testing.T) {
	bracketed := discovery.Candidate{Name: "[::1]", Address: "[::1]", Route: discovery.RouteSSH, SSHTarget: "user@[::1]"}
	command, ok := addCommand(bracketed)
	want := "herrscher host add '[::1]' --ssh 'user@[::1]' --workspace PATH_TO_WORKSPACE"
	if !ok || command != want {
		t.Fatalf("got %q, ok %v; want %q", command, ok, want)
	}
}

func TestTheAddCommandLeavesPlainTargetsUnquoted(t *testing.T) {
	plain := discovery.Candidate{Name: "build1", Address: "build1", Route: discovery.RouteSSH, SSHTarget: "build1"}
	command, ok := addCommand(plain)
	if !ok || strings.Contains(command, "'") {
		t.Fatalf("got %q, ok %v; want no quoting", command, ok)
	}
}

func writeStateConfig(t *testing.T, body string) {
	t.Helper()
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	if err := os.WriteFile(filepath.Join(stateDir, "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWithoutTheFlagTheProbeUsesTheConfiguredTailnetPort(t *testing.T) {
	writeStateConfig(t, `{"deviceTailscale":{"port":7443}}`)
	port, err := tailnetProbePort(newHostMessages(), contracts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	if port != 7443 {
		t.Fatalf("probed port %d, want the configured 7443", port)
	}
}

func TestTheFlagWinsOverTheConfiguredTailnetPort(t *testing.T) {
	writeStateConfig(t, `{"deviceTailscale":{"port":7443}}`)
	port, err := tailnetProbePort(newHostMessages(), contracts.Input{Args: map[string]string{paramTailnetPort: "8443"}})
	if err != nil {
		t.Fatal(err)
	}
	if port != 8443 {
		t.Fatalf("probed port %d, want the flag 8443", port)
	}
}

func TestAnInvalidTailnetPortFlagProbesNothing(t *testing.T) {
	writeStateConfig(t, `{"deviceTailscale":{"port":7443}}`)
	for _, raw := range []string{"0", "65536", "-1", "port"} {
		port, err := tailnetProbePort(newHostMessages(), contracts.Input{Args: map[string]string{paramTailnetPort: raw}})
		if !errors.Is(err, errTailnetPort) || port != 0 {
			t.Fatalf("flag %q gave port %d and %v, want no port and errTailnetPort", raw, port, err)
		}
	}
}

func TestWithoutFlagOrConfiguredPortNothingIsProbed(t *testing.T) {
	writeStateConfig(t, `{}`)
	port, err := tailnetProbePort(newHostMessages(), contracts.Input{})
	if err != nil || port != 0 {
		t.Fatalf("got port %d and %v, want no probe", port, err)
	}
}

func TestAMalformedConfigFailsTheDiscoveryWithoutTheFlag(t *testing.T) {
	writeStateConfig(t, `{"deviceTailscale":`)
	if _, err := tailnetProbePort(newHostMessages(), contracts.Input{}); err == nil {
		t.Fatal("a malformed config.json was read as no port")
	}
	port, err := tailnetProbePort(newHostMessages(), contracts.Input{Args: map[string]string{paramTailnetPort: "8443"}})
	if err != nil || port != 8443 {
		t.Fatalf("with the flag the config must not be read, got %d and %v", port, err)
	}
}
