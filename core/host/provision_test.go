package host

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type scriptedRunner struct {
	mu      sync.Mutex
	replies []string
	seen    [][]string
	copies  [][2]string
}

func (s *scriptedRunner) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen = append(s.seen, argv)
	body := "true"
	if len(s.seen) <= len(s.replies) {
		body = s.replies[len(s.seen)-1]
	}
	return exec.CommandContext(ctx, "sh", "-c", body)
}

func (s *scriptedRunner) Copy(ctx context.Context, src, dst string) *exec.Cmd {
	s.copies = append(s.copies, [2]string{src, dst})
	return exec.CommandContext(ctx, "true")
}

func (s *scriptedRunner) Describe() string { return "scripted" }

func TestPlatformFromUname(t *testing.T) {
	cases := []struct{ in, goos, goarch string }{
		{"Linux x86_64\n", "linux", "amd64"},
		{"Linux aarch64", "linux", "arm64"},
		{"Darwin arm64", "darwin", "arm64"},
	}
	for _, c := range cases {
		goos, goarch, err := platformFromUname(c.in)
		if err != nil || goos != c.goos || goarch != c.goarch {
			t.Errorf("platformFromUname(%q) = (%q,%q,%v)", c.in, goos, goarch, err)
		}
	}
	for _, bad := range []string{"", "Linux", "Plan9 x86_64", "Linux vax"} {
		if _, _, err := platformFromUname(bad); err == nil {
			t.Errorf("platformFromUname(%q) accepted the unsupported", bad)
		}
	}
}

func TestProvisionRefusesWithoutASourceCheckout(t *testing.T) {
	_, err := provisionHost(context.Background(), clitext.NewMessages(), clitext.NewMessages(), fixedLanguageSource(i18n.English), &scriptedRunner{}, state.Host{AllProjects: true, Name: "build1", SSH: "me@b1"}, "")
	if err == nil {
		t.Fatal("want a refusal")
	}
	if !strings.Contains(err.Error(), "set source") {
		t.Fatalf("the refusal does not point at the fix: %v", err)
	}
}

func TestProvisionStopsOnAnUnsupportedPlatform(t *testing.T) {
	run := &scriptedRunner{replies: []string{"printf 'Plan9 vax'"}}
	_, err := provisionHost(context.Background(), clitext.NewMessages(), clitext.NewMessages(), fixedLanguageSource(i18n.English), run, state.Host{AllProjects: true, Name: "build1", SSH: "me@b1"}, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("want an unsupported-platform refusal, got %v", err)
	}
	if len(run.copies) != 0 {
		t.Fatalf("it copied something anyway: %v", run.copies)
	}
}

func TestCheckReportsTheFourPoints(t *testing.T) {
	run := &scriptedRunner{replies: []string{
		"true",
		"true",
		"true",
		"true",
	}}
	rep := checkHost(context.Background(), run, state.Host{AllProjects: true, Name: "build1", SSH: "me@b1", Workspace: "/srv/work", Bin: "/hs", Version: "abc1234"}, "abc1234", checkNotes{messages: clitext.NewMessages(), lang: i18n.English})
	if !rep.Reachable || !flagTrue(rep.Workspace) || !flagTrue(rep.Git) || rep.Herrscher == "" {
		t.Fatalf("report = %+v", rep)
	}
	if rep.Drift {
		t.Fatalf("no drift expected: %+v", rep)
	}
}

func TestCheckReportsVersionDrift(t *testing.T) {
	run := &scriptedRunner{replies: []string{"true", "true", "true", "true"}}
	rep := checkHost(context.Background(), run, state.Host{AllProjects: true, Name: "build1", SSH: "me@b1", Workspace: "/srv/work", Bin: "/hs", Version: "old1234"}, "new5678", checkNotes{messages: clitext.NewMessages(), lang: i18n.English})
	if !rep.Drift {
		t.Fatal("want drift")
	}
	if !strings.Contains(strings.Join(rep.Notes, " "), "host provision") {
		t.Fatalf("the note does not point at the fix: %v", rep.Notes)
	}
}

func TestCheckOnAnUnreachableHostSaysSoAndStops(t *testing.T) {
	run := &scriptedRunner{replies: []string{"exit 255"}}
	rep := checkHost(context.Background(), run, state.Host{AllProjects: true, Name: "build1", SSH: "me@b1", Workspace: "/srv/work", Bin: "/hs"}, "v", checkNotes{messages: clitext.NewMessages(), lang: i18n.English})
	if rep.Reachable {
		t.Fatal("want unreachable")
	}
	if len(run.seen) != 1 {
		t.Fatalf("an unreachable host was asked %d questions, want 1", len(run.seen))
	}
}

func TestCheckSaysWhenNothingIsProvisioned(t *testing.T) {
	run := &scriptedRunner{replies: []string{"true", "true", "true"}}
	rep := checkHost(context.Background(), run, state.Host{AllProjects: true, Name: "build1", SSH: "me@b1", Workspace: "/srv/work"}, "v", checkNotes{messages: clitext.NewMessages(), lang: i18n.English})
	if rep.Herrscher != "" {
		t.Fatalf("Herrscher = %q, want empty", rep.Herrscher)
	}
	if !strings.Contains(strings.Join(rep.Notes, " "), "host provision") {
		t.Fatalf("notes = %v", rep.Notes)
	}
}

type steppedRunner struct {
	mu      sync.Mutex
	arrived int
	all     chan struct{}
	delay   map[string]time.Duration
	refuse  bool
}

func newSteppedRunner(delay map[string]time.Duration, refuse bool) *steppedRunner {
	return &steppedRunner{all: make(chan struct{}), delay: delay, refuse: refuse}
}

func (s *steppedRunner) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	if len(argv) == 1 && argv[0] == valueTrue {
		return exec.CommandContext(ctx, "sh", "-c", "true")
	}
	s.mu.Lock()
	s.arrived++
	if s.arrived == 3 {
		close(s.all)
	}
	s.mu.Unlock()
	select {
	case <-s.all:
	case <-time.After(10 * time.Second):
		return exec.CommandContext(ctx, "sh", "-c", "echo no other probe started >&2; exit 1")
	}
	time.Sleep(s.delay[argv[0]])
	if s.refuse {
		return exec.CommandContext(ctx, "sh", "-c", "echo refused >&2; exit 1")
	}
	return exec.CommandContext(ctx, "sh", "-c", "true")
}

func (s *steppedRunner) Copy(ctx context.Context, _, _ string) *exec.Cmd {
	return exec.CommandContext(ctx, "true")
}

func (s *steppedRunner) Describe() string { return "stepped" }

func TestCheckRunsItsIndependentChecksTogether(t *testing.T) {
	run := newSteppedRunner(nil, false)
	rep := checkHost(t.Context(), run, state.Host{AllProjects: true, Name: "build1", SSH: "me@b1", Workspace: "/srv/work", Bin: "/hs", Version: "abc1234"}, "abc1234", checkNotes{messages: clitext.NewMessages(), lang: i18n.English})
	if rep.Herrscher != "abc1234" || !flagTrue(rep.Workspace) || !flagTrue(rep.Git) {
		t.Fatalf("the checks did not all answer together: %+v", rep)
	}
}

func TestCheckKeepsItsNotesInSequenceWhenChecksFinishOutOfOrder(t *testing.T) {
	run := newSteppedRunner(map[string]time.Duration{"/hs": 150 * time.Millisecond, "test": 80 * time.Millisecond}, true)
	rep := checkHost(t.Context(), run, state.Host{AllProjects: true, Name: "build1", SSH: "me@b1", Workspace: "/srv/work", Bin: "/hs"}, "v", checkNotes{messages: clitext.NewMessages(), lang: i18n.English})
	notes := strings.Join(rep.Notes, "\n")
	binary := strings.Index(notes, "does not answer --help")
	workspace := strings.Index(notes, "is not a directory over there")
	git := strings.Index(notes, "git is not on the remote PATH")
	if binary < 0 || workspace < 0 || git < 0 || binary >= workspace || workspace >= git {
		t.Fatalf("notes out of sequence: %v", rep.Notes)
	}
}
