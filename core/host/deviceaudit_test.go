package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/metrics"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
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

func (r *recordedCommands) ExportCommand(_ context.Context, command otelexport.Command) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.commands = append(r.commands, command)
	return nil
}

func (r *recordedCommands) all() []otelexport.Command {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]otelexport.Command(nil), r.commands...)
}

func requireAuditLine(t *testing.T, logged string, pairs ...string) {
	t.Helper()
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
			return
		}
	}
	t.Fatalf("no device command line with %v in:\n%s", pairs, logged)
}

func requireOneCommand(t *testing.T, spans *recordedCommands) otelexport.Command {
	t.Helper()
	commands := spans.all()
	if len(commands) != 1 {
		t.Fatalf("exported %d commands, want 1: %+v", len(commands), commands)
	}
	return commands[0]
}

func auditedRig(t *testing.T, spans commandExporter, counts *metrics.Registry) deviceRig {
	t.Helper()
	fixture := newDeviceFixtureAt(t, time.Now)
	fixture.hub.deviceSpans = spans
	fixture.hub.metrics = counts
	ctx, cancel := context.WithCancel(t.Context())
	listener, err := openDeviceListener(ctx, newHostMessages(), "127.0.0.1:0", fixture.st, time.Now)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	released := serveDevices(ctx, listener, fixture.hub)
	t.Cleanup(func() {
		cancel()
		<-released
	})
	return fixture.rig(listener.listener.Addr().String(), listener)
}

func auditedTailnetRig(t *testing.T, client tailscale.Client, spans commandExporter) deviceRig {
	t.Helper()
	fixture := newDeviceFixtureAt(t, time.Now)
	fixture.hub.deviceSpans = spans
	ctx, cancel := context.WithCancel(t.Context())
	server, err := loadDeviceServer(ctx, newHostMessages(), fixture.st, time.Now, tailnetTestAddresses().hosts())
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	route, err := listenTailnet(ctx, newHostMessages(), server, tailnetTestAddresses(), 0, client)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	released := serveDevices(ctx, route, fixture.hub)
	t.Cleanup(func() {
		cancel()
		<-released
	})
	return fixture.rig(route.listener.Addr().String(), route)
}

func TestAnAcceptedDeviceCommandIsAuditedWithItsDeviceRoleRouteAndVerb(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	counts := metrics.NewRegistry()
	rig := auditedRig(t, spans, counts)
	creds, _ := rig.pairAndApprove("owner")
	if resp := deviceCommand(t, creds, rig.addr, "device", "list"); resp.Err != nil {
		t.Fatalf("device list: %v", *resp.Err)
	}
	id := rig.deviceID().String()
	requireAuditLine(t, logged.String(), "device="+id, "role=owner", "route=local", "verb=device", "subverb=list", "outcome=accepted", "duration=")

	command := requireOneCommand(t, spans)
	want := otelexport.Command{Device: id, Role: "owner", Route: "local", Verb: "device", Subverb: "list", Outcome: otelexport.CommandAccepted}
	if command.Device != want.Device || command.Role != want.Role || command.Route != want.Route || command.Verb != want.Verb || command.Subverb != want.Subverb || command.Outcome != want.Outcome {
		t.Fatalf("exported %+v, want %+v", command, want)
	}
	if command.Ended.Before(command.Started) {
		t.Fatalf("span ends before it starts: %+v", command)
	}
	if got := counts.Snapshot().DeviceCommands; len(got) != 1 || got[0].Outcome != "accepted" || got[0].Role != "owner" || got[0].Count != 1 {
		t.Fatalf("device command counts = %+v", got)
	}
}

func TestARoleRefusalIsAuditedAsRefusedByRole(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	counts := metrics.NewRegistry()
	rig := auditedRig(t, spans, counts)
	creds, _ := rig.pairAndApprove("observer")
	if resp := deviceCommand(t, creds, rig.addr, "env", "set", "--key", "GATEWAY_BOT_TOKEN", "--value", "intrus"); resp.Err == nil {
		t.Fatal("an observer wrote a secret")
	}
	requireAuditLine(t, logged.String(), "role=observer", "verb=env", "subverb=set", "outcome=refused_role")
	if command := requireOneCommand(t, spans); command.Outcome != otelexport.CommandRefusedByRole {
		t.Fatalf("outcome = %q, want refused_role", command.Outcome)
	}
	if got := counts.Snapshot().DeviceCommands; len(got) != 1 || got[0].Outcome != "refused_role" || got[0].Role != "observer" {
		t.Fatalf("device command counts = %+v", got)
	}
}

func TestASecretPassedToEnvSetNeverReachesTheLogTheSpanOrTheCounts(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	counts := metrics.NewRegistry()
	rig := auditedRig(t, spans, counts)
	creds, _ := rig.pairAndApprove("owner")
	if resp := deviceCommand(t, creds, rig.addr, "env", "set", "--key", "GATEWAY_BOT_TOKEN", "--value", auditSecret); resp.Err != nil {
		t.Fatalf("owner env set: %v", *resp.Err)
	}
	requireAuditLine(t, logged.String(), "verb=env", "subverb=set", "outcome=accepted")
	if strings.Contains(logged.String(), auditSecret) {
		t.Fatalf("the secret reached the log:\n%s", logged.String())
	}
	command := requireOneCommand(t, spans)
	if strings.Contains(fmt.Sprintf("%+v", command), auditSecret) {
		t.Fatalf("the secret reached the span: %+v", command)
	}
	if command.Verb != "env" || command.Subverb != "set" {
		t.Fatalf("verb = %q %q, want env set", command.Verb, command.Subverb)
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
	creds, _ := rig.pairAndApprove("owner")
	if resp := deviceCommand(t, creds, rig.addr, "nosuchverb", auditSecret); resp.Err == nil {
		t.Fatal("an unknown verb ran")
	}
	requireAuditLine(t, logged.String(), "verb=unknown", "outcome=error")
	if strings.Contains(logged.String(), auditSecret) {
		t.Fatalf("an argument reached the log:\n%s", logged.String())
	}
	command := requireOneCommand(t, spans)
	if command.Verb != unknownVerb || command.Outcome != otelexport.CommandErrored {
		t.Fatalf("exported %+v", command)
	}
}

func TestATailnetCommandIsAuditedAsTailnet(t *testing.T) {
	logged := captureLog(t)
	spans := &recordedCommands{}
	fake := newFakeTailscaled()
	rig := auditedTailnetRig(t, fake.client(t), spans)
	creds, _ := pairOverTailnet(t, rig)
	if resp := deviceCommand(t, creds, rig.addr, "schedule", "list"); resp.Err != nil {
		t.Fatalf("schedule list: %v", *resp.Err)
	}
	requireAuditLine(t, logged.String(), "route=tailnet", "verb=schedule", "subverb=list", "outcome=accepted")
	if command := requireOneCommand(t, spans); command.Route != pairingRouteTailnet {
		t.Fatalf("route = %q, want tailnet", command.Route)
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
			creds, _ := rig.pairAndApprove("owner")
			if resp := deviceCommand(t, creds, rig.addr, "device", "list"); resp.Err != nil {
				t.Fatalf("device list: %v", *resp.Err)
			}
			requireAuditLine(t, logged.String(), "outcome=accepted")
		})
	}
}

func TestTheOutcomeOfAFailedCommandNamesItsKind(t *testing.T) {
	human := localizedHostError{text: "answered by the owner", cause: errHumanAnswerRole}
	for _, tc := range []struct {
		name string
		err  error
		want otelexport.CommandOutcome
	}{
		{name: "accepted", err: nil, want: otelexport.CommandAccepted},
		{name: "no roles", err: errDeviceNeedsRoles, want: otelexport.CommandRefusedByRole},
		{name: "role table", err: errRoleNeedsLocal, want: otelexport.CommandRefusedByRole},
		{name: "scoped answer", err: errScopedAnswerRole, want: otelexport.CommandRefusedByRole},
		{name: "access denied", err: &accessDeniedError{Reason: "no"}, want: otelexport.CommandRefusedByRole},
		{name: "human answer", err: human, want: otelexport.CommandRefusedHuman},
		{name: "wrapped human answer", err: fmt.Errorf("approve: %w", errHumanAnswerRole), want: otelexport.CommandRefusedHuman},
		{name: "failure", err: errors.New("boom"), want: otelexport.CommandErrored},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := commandOutcomeOf(tc.err); got != tc.want {
				t.Fatalf("outcome = %q, want %q", got, tc.want)
			}
		})
	}
}
