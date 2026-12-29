package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access/accesscmd"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/devicelink"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/devices/audit"
	"github.com/Herrscherd/herrscher/core/internal/devices/devicescmd"
	"github.com/Herrscherd/herrscher/core/internal/metrics"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
	"github.com/Herrscherd/herrscher/core/internal/tailscale/tailscaletest"
	"github.com/Herrscherd/herrscher/core/otelexport"
)

const auditSecret = "valeur-secrete-7f3"

type auditLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *auditLog) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *auditLog) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func captureLog(t *testing.T) *auditLog {
	t.Helper()
	out := &auditLog{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return out
}

type recordedCommands struct {
	mu       sync.Mutex
	commands []otelexport.Command
}

func (r *recordedCommands) ExportCommand(_ context.Context, recorded otelexport.Command) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.commands = append(r.commands, recorded)
}

func (r *recordedCommands) all() []otelexport.Command {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]otelexport.Command(nil), r.commands...)
}

func countAuditLines(logged string, pairs ...string) int {
	count := 0
	for _, line := range strings.Split(logged, "\n") {
		if !strings.Contains(line, `msg="device command"`) {
			continue
		}
		matches := true
		for _, pair := range pairs {
			if !strings.Contains(line, pair) {
				matches = false
				break
			}
		}
		if matches {
			count++
		}
	}
	return count
}

func requireAuditLine(t *testing.T, logged string, pairs ...string) {
	t.Helper()
	if countAuditLines(logged, pairs...) == 0 {
		t.Fatalf("no device command line with %v in:\n%s", pairs, logged)
	}
}

func requireOneCommand(t *testing.T, spans *recordedCommands) otelexport.Command {
	t.Helper()
	commands := spans.all()
	if len(commands) != 1 {
		t.Fatalf("exported %d commands, want 1: %+v", len(commands), commands)
	}
	return commands[0]
}

type steppedClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *steppedClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *steppedClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func auditedRig(t *testing.T, spans commandExporter, counts *metrics.Registry, adjustments ...func(*hubNeeds)) deviceRig {
	t.Helper()
	return auditedRigAt(t, spans, counts, time.Now, adjustments...)
}

func auditedRigAt(t *testing.T, spans commandExporter, counts *metrics.Registry, now func() time.Time, adjustments ...func(*hubNeeds)) deviceRig {
	t.Helper()
	audited := func(needs *hubNeeds) {
		needs.deviceSpans = spans
		needs.metrics = counts
		needs.now = now
		needs.approvals = testApprovals(t)
	}
	fixture := newDeviceFixture(t, time.Now, append([]func(*hubNeeds){audited}, adjustments...)...)
	rig, err := fixture.serve(devicelink.Settings{Listen: "127.0.0.1:0"}, tailscale.Client{})
	if err != nil {
		t.Fatal(err)
	}
	return rig
}

func auditedTailnetRig(t *testing.T, client tailscale.Client, spans commandExporter) deviceRig {
	t.Helper()
	const attempts = 5
	fixture := newDeviceFixture(t, time.Now, func(needs *hubNeeds) { needs.deviceSpans = spans })
	for range attempts {
		port := freeLocalPort(t)
		rig, err := fixture.serve(devicelink.Settings{TailnetPort: port}, client)
		if err == nil {
			rig.addr = net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
			return rig
		}
		if !errors.Is(err, syscall.EADDRINUSE) {
			t.Fatal(err)
		}
	}
	t.Fatalf("no free tailnet port after %d attempts", attempts)
	return deviceRig{}
}

func TestAnAcceptedDeviceCommandIsAuditedWithItsDeviceRoleRouteAndVerb(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	counts := metrics.NewRegistry()
	rig := auditedRig(t, spans, counts)
	creds := rig.pairAndApprove("owner")
	if resp := deviceCommand(t, creds, rig.addr, "device", "list"); resp.Err != nil {
		t.Fatalf("device list: %v", *resp.Err)
	}
	id := rig.deviceID().String()
	requireAuditLine(t, logged.String(), "device="+id, "role=owner", "route=local", "verb=device", "subverb=list", "outcome=accepted", "duration=")

	recorded := requireOneCommand(t, spans)
	want := otelexport.Command{Device: id, Role: "owner", Route: "local", Verb: "device", Subverb: "list", Outcome: string(audit.Accepted)}
	if recorded.Device != want.Device || recorded.Role != want.Role || recorded.Route != want.Route || recorded.Verb != want.Verb || recorded.Subverb != want.Subverb || recorded.Outcome != want.Outcome {
		t.Fatalf("exported %+v, want %+v", recorded, want)
	}
	if recorded.Ended.Before(recorded.Started) {
		t.Fatalf("span ends before it starts: %+v", recorded)
	}
	if got := counts.Snapshot().DeviceCommands; len(got) != 1 || got[0].Outcome != "accepted" || got[0].Role != "owner" || got[0].Count != 1 {
		t.Fatalf("device command counts = %+v", got)
	}
}

func TestTheAuditedDurationIsTheTimeTheCommandTook(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	clock := &steppedClock{now: time.Unix(1000, 0)}
	rig := auditedRigAt(t, spans, nil, clock.Now)
	const took = 2 * time.Second
	timed := command.Family(mustName(t, "timed"), contracts.RoleOperator, command.Leaf(mustName(t, "run"), contracts.EffectWrite, func(context.Context, command.Input) (contracts.Result, error) {
		clock.advance(took)
		return contracts.Result{}, nil
	}))
	if err := rig.reg.Mount(command.Native(), timed); err != nil {
		t.Fatal(err)
	}
	creds := rig.pairAndApprove("owner")
	if resp := deviceCommand(t, creds, rig.addr, "timed", "run"); resp.Err != nil {
		t.Fatalf("timed run: %v", *resp.Err)
	}
	requireAuditLine(t, logged.String(), "verb=timed", "subverb=run", "outcome=accepted", "duration=2s")
	recorded := requireOneCommand(t, spans)
	if got := recorded.Ended.Sub(recorded.Started); got != took {
		t.Fatalf("the span lasted %v, want %v: %+v", got, took, recorded)
	}
}

func TestARoleRefusalIsAuditedAsRefusedByRole(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	counts := metrics.NewRegistry()
	rig := auditedRig(t, spans, counts)
	creds := rig.pairAndApprove("viewer")
	if resp := deviceCommand(t, creds, rig.addr, "env", "set", "--key", "GATEWAY_BOT_TOKEN", "--value", "intrus"); resp.Err == nil {
		t.Fatal("a viewer wrote a secret")
	}
	requireAuditLine(t, logged.String(), "role=viewer", "verb=env", "subverb=set", "outcome=refused_role")
	if recorded := requireOneCommand(t, spans); recorded.Outcome != string(audit.RefusedByRole) {
		t.Fatalf("outcome = %q, want refused_role", recorded.Outcome)
	}
	if got := counts.Snapshot().DeviceCommands; len(got) != 1 || got[0].Outcome != "refused_role" || got[0].Role != "viewer" {
		t.Fatalf("device command counts = %+v", got)
	}
}

func TestASecretPassedToEnvSetNeverReachesTheLogTheSpanOrTheCounts(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	counts := metrics.NewRegistry()
	rig := auditedRig(t, spans, counts)
	creds := rig.pairAndApprove("owner")
	if resp := deviceCommand(t, creds, rig.addr, "env", "set", "--key", "GATEWAY_BOT_TOKEN", "--value", auditSecret); resp.Err != nil {
		t.Fatalf("owner env set: %v", *resp.Err)
	}
	requireAuditLine(t, logged.String(), "verb=env", "subverb=set", "outcome=accepted")
	if strings.Contains(logged.String(), auditSecret) {
		t.Fatalf("the secret reached the log:\n%s", logged.String())
	}
	recorded := requireOneCommand(t, spans)
	if strings.Contains(fmt.Sprintf("%+v", recorded), auditSecret) {
		t.Fatalf("the secret reached the span: %+v", recorded)
	}
	if recorded.Verb != "env" || recorded.Subverb != "set" {
		t.Fatalf("verb = %q %q, want env set", recorded.Verb, recorded.Subverb)
	}
	for _, count := range counts.Snapshot().DeviceCommands {
		if strings.Contains(fmt.Sprintf("%+v", count), auditSecret) {
			t.Fatalf("the secret reached the counts: %+v", count)
		}
	}
}

func TestAnUnknownVerbIsAuditedWithoutItsArguments(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	rig := auditedRig(t, spans, nil)
	creds := rig.pairAndApprove("owner")
	if resp := deviceCommand(t, creds, rig.addr, "nosuchverb", auditSecret); resp.Err == nil {
		t.Fatal("an unknown verb ran")
	}
	requireAuditLine(t, logged.String(), "verb=unknown", "outcome=error")
	if strings.Contains(logged.String(), auditSecret) {
		t.Fatalf("an argument reached the log:\n%s", logged.String())
	}
	recorded := requireOneCommand(t, spans)
	if recorded.Verb != audit.UnknownVerb || recorded.Outcome != string(audit.Errored) {
		t.Fatalf("exported %+v", recorded)
	}
}

func TestATailnetCommandIsAuditedAsTailnet(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	fake := tailscaletest.NewDaemon()
	rig := auditedTailnetRig(t, fake.Client(t), spans)
	creds := rig.pairAndApprove("viewer")
	if resp := deviceCommand(t, creds, rig.addr, "schedule", "list"); resp.Err != nil {
		t.Fatalf("schedule list: %v", *resp.Err)
	}
	requireAuditLine(t, logged.String(), "route=tailnet", "verb=schedule", "subverb=list", "outcome=accepted")
	if recorded := requireOneCommand(t, spans); recorded.Route != devices.RouteTailnet {
		t.Fatalf("route = %q, want tailnet", recorded.Route)
	}
}

func TestATailnetRefusalByRoleIsAuditedOnTheTailnetRoute(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	fake := tailscaletest.NewDaemon()
	rig := auditedTailnetRig(t, fake.Client(t), spans)
	creds := rig.pairAndApprove("viewer")
	if resp := deviceCommand(t, creds, rig.addr, "env", "set", "--key", "GATEWAY_BOT_TOKEN", "--value", "intrus"); resp.Err == nil {
		t.Fatal("a viewer wrote a secret over the tailnet")
	}
	requireAuditLine(t, logged.String(), "route=tailnet", "role=viewer", "verb=env", "subverb=set", "outcome=refused_role")
	if recorded := requireOneCommand(t, spans); recorded.Route != devices.RouteTailnet || recorded.Outcome != string(audit.RefusedByRole) {
		t.Fatalf("exported %+v, want a tailnet refusal by role", recorded)
	}
}

func TestWithoutAnExportTheCommandStillRunsAndIsStillLogged(t *testing.T) {
	for name, spans := range map[string]commandExporter{
		"no exporter":       nil,
		"disabled exporter": otelexport.Exporter{},
	} {
		t.Run(name, func(t *testing.T) {
			logged := captureLog(t)
			rig := auditedRig(t, spans, metrics.NewRegistry())
			creds := rig.pairAndApprove("owner")
			if resp := deviceCommand(t, creds, rig.addr, "device", "list"); resp.Err != nil {
				t.Fatalf("device list: %v", *resp.Err)
			}
			requireAuditLine(t, logged.String(), "outcome=accepted")
		})
	}
}

func TestTheOutcomeOfAFailedCommandNamesItsKind(t *testing.T) {
	human := cli.Phrase("answered by the owner", admission.ErrHumanAnswerRole)
	for _, tc := range []struct {
		name string
		err  error
		want audit.Outcome
	}{
		{name: "accepted", err: nil, want: audit.Accepted},
		{name: "no roles", err: devicescmd.ErrNeedsRoles, want: audit.RefusedByRole},
		{name: "role table", err: accesscmd.ErrNeedsLocal, want: audit.RefusedByRole},
		{name: "scoped answer", err: admission.ErrScopedAnswerRole, want: audit.RefusedByRole},
		{name: "access denied", err: &admission.DeniedError{Reason: "no"}, want: audit.RefusedByRole},
		{name: "human answer", err: human, want: audit.RefusedHuman},
		{name: "wrapped human answer", err: fmt.Errorf("approve: %w", admission.ErrHumanAnswerRole), want: audit.RefusedHuman},
		{name: "failure", err: errors.New("boom"), want: audit.Errored},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := commandOutcomeOf(tc.err); got != tc.want {
				t.Fatalf("outcome = %q, want %q", got, tc.want)
			}
		})
	}
}

var errNeverCancelled = errors.New("the command was never cancelled")

func rawDeviceCommand(t *testing.T, creds devicelink.Credentials, addr string, payload []byte) protocol.CommandResponse {
	t.Helper()
	conn, err := devicelink.Dial(t.Context(), addr, creds, devicelink.ChannelCommand)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer obs.CloseRead(conn)
	return writeRawCommand(t, conn, payload)
}

func TestAMalformedRequestFromADeviceIsAuditedWithoutItsContent(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	counts := metrics.NewRegistry()
	rig := auditedRig(t, spans, counts)
	creds := rig.pairAndApprove("owner")
	for _, payload := range []string{`{"argv":[]}`, "pas du json " + auditSecret} {
		if resp := rawDeviceCommand(t, creds, rig.addr, []byte(payload)); resp.Err == nil {
			t.Fatalf("the malformed request %q was not refused", payload)
		}
	}
	if got := countAuditLines(logged.String(), "role=owner", "route=local", "verb=unknown", "outcome=error"); got != 2 {
		t.Fatalf("%d malformed-request lines, want 2 in:\n%s", got, logged.String())
	}
	if strings.Contains(logged.String(), auditSecret) {
		t.Fatalf("the content of a malformed request reached the log:\n%s", logged.String())
	}
	commands := spans.all()
	if len(commands) != 2 {
		t.Fatalf("exported %d commands, want 2: %+v", len(commands), commands)
	}
	for _, recorded := range commands {
		if recorded.Verb != audit.UnknownVerb || recorded.Outcome != string(audit.Errored) || recorded.Subverb != "" || recorded.Route != devices.RouteLocal {
			t.Fatalf("exported %+v, want an errored unknown verb on the local route", recorded)
		}
	}
	if strings.Contains(fmt.Sprintf("%+v", commands), auditSecret) {
		t.Fatalf("the content of a malformed request reached the span: %+v", commands)
	}
	for _, count := range counts.Snapshot().DeviceCommands {
		if strings.Contains(fmt.Sprintf("%+v", count), auditSecret) || count.Outcome != "error" || count.Count != 2 {
			t.Fatalf("device command counts = %+v, want two errors", counts.Snapshot().DeviceCommands)
		}
	}
}

func TestAHangUpMidCommandIsAuditedAsErrored(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	rig := auditedRig(t, spans, nil)
	creds := rig.pairAndApprove("owner")
	outcome := make(chan error, 1)
	slow := command.Family(mustName(t, "slow"), contracts.RoleOperator, command.Leaf(mustName(t, "wait"), contracts.EffectWrite, func(ctx context.Context, _ command.Input) (contracts.Result, error) {
		select {
		case <-ctx.Done():
			outcome <- ctx.Err()
			return contracts.Result{}, ctx.Err()
		case <-time.After(deviceTestTimeout):
			outcome <- errNeverCancelled
			return contracts.Result{}, errNeverCancelled
		}
	}))
	if err := rig.reg.Mount(command.Native(), slow); err != nil {
		t.Fatal(err)
	}
	conn, err := devicelink.Dial(t.Context(), rig.addr, creds, devicelink.ChannelCommand)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	if _, err := conn.Write([]byte(`{"argv":["slow","wait"]}` + "\n")); err != nil {
		t.Fatal(err)
	}
	obs.CloseRead(conn)
	waitForDevice(t, func() bool { return len(spans.all()) == 1 })
	if got := <-outcome; !errors.Is(got, context.Canceled) {
		t.Fatalf("the command ended with %v, want its context cancelled by the hang-up", got)
	}
	requireAuditLine(t, logged.String(), "verb=slow", "subverb=wait", "outcome=error")
	if recorded := requireOneCommand(t, spans); recorded.Outcome != string(audit.Errored) {
		t.Fatalf("outcome = %q, want error", recorded.Outcome)
	}
}

func TestAnApprovalAnsweredByAnOperatorIsAuditedAsRefusedHuman(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	counts := metrics.NewRegistry()
	const approvalID = "audit-human"
	approvals := testApprovals(t, named(approvalID))
	rig := auditedRig(t, spans, counts, func(needs *hubNeeds) { needs.approvals = approvals })
	if err := mountApproveFamily(rig.reg, clitext.NewMessages(), fixedLanguage(i18n.English), rig.st, rig.hub.approvals, consentOver(rig.st, rig.hub.approvals), nil, accessOver(t, rig.st, newSessionTable(tableNeeds{messages: clitext.NewMessages(), language: fixedLanguageSource(i18n.English)})), nil); err != nil {
		t.Fatal(err)
	}
	operator := rig.pairAndApprove("operator")
	askAndWait(t, rig.hub.approvals, "s1", approval.Request{Tool: "Bash", Subject: "herrscher device pair"})
	if resp := deviceCommand(t, operator, rig.addr, "approve", "allow", approvalID); resp.Err == nil {
		t.Fatal("an operator answered a request only the owner may answer")
	}
	if _, still := rig.hub.approvals.Find(approvalID); !still {
		t.Fatal("the refused answer settled the approval")
	}
	requireAuditLine(t, logged.String(), "role=operator", "verb=approve", "subverb=allow", "outcome=refused_human")
	if recorded := requireOneCommand(t, spans); recorded.Outcome != string(audit.RefusedHuman) || recorded.Role != "operator" {
		t.Fatalf("exported %+v, want refused_human by an operator", recorded)
	}
	if got := counts.Snapshot().DeviceCommands; len(got) != 1 || got[0].Outcome != "refused_human" || got[0].Role != "operator" {
		t.Fatalf("device command counts = %+v", got)
	}
}

func TestAMalformedRequestIsAuditedWhenTheRoleTableCannotBeRead(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	counts := metrics.NewRegistry()
	rig := auditedRig(t, spans, counts)
	creds := rig.pairAndApprove("owner")
	if _, err := rig.st.SetRole("chat:99", "bogus", ""); err != nil {
		t.Fatal(err)
	}
	if resp := rawDeviceCommand(t, creds, rig.addr, []byte(`{"argv":[]}`)); resp.Err == nil {
		t.Fatal("the malformed request was not refused")
	}
	if got := countAuditLines(logged.String(), "verb=unknown", "outcome=error"); got != 1 {
		t.Fatalf("%d malformed-request lines, want 1 in:\n%s", got, logged.String())
	}
	if commands := spans.all(); len(commands) != 1 || commands[0].Outcome != string(audit.Errored) {
		t.Fatalf("exported %+v, want one errored command", commands)
	}
}

func freeLocalPort(t *testing.T) int {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address, isTCP := listener.Addr().(*net.TCPAddr)
	if !isTCP {
		t.Fatal("a TCP listener must have a TCP address")
	}
	obs.LogCleanup(listener.Close())
	return address.Port
}
