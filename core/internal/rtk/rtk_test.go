package rtk

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func fakeRTK(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), Binary)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatalf("write fake rtk: %v", err)
	}
	return path
}

func writeSettings(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(backendfixture.SettingsFile))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create settings directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	return dir
}

func absentLook(string) (string, error) { return "", errors.New("not found") }

func TestProbeAbsentWhenNotOnPath(t *testing.T) {
	status := Probe(context.Background(), absentLook, t.TempDir())
	if status.Present || status.Version != "" || status.UserHook {
		t.Fatalf("absent rtk probed as %+v", status)
	}
}

func TestProbeReadsTheVersionOfTheBinaryFound(t *testing.T) {
	path := fakeRTK(t, `echo "rtk 1.0.1"`)
	status := Probe(context.Background(), func(string) (string, error) { return path, nil }, t.TempDir())
	if !status.Present || status.Version != "1.0.1" {
		t.Fatalf("probed as %+v, want present at 1.0.1", status)
	}
}

func TestProbeKeepsPresenceWhenVersionIsUnreadable(t *testing.T) {
	path := fakeRTK(t, `echo "something else"; exit 1`)
	status := Probe(context.Background(), func(string) (string, error) { return path, nil }, t.TempDir())
	if !status.Present || status.Version != "" {
		t.Fatalf("probed as %+v, want present with no version", status)
	}
}

func TestProbeSeesTheUserHookWhenRTKIsAbsent(t *testing.T) {
	home := writeSettings(t, t.TempDir(), `{"hooks":["rtk hook run"]}`)
	status := Probe(context.Background(), absentLook, home)
	if status.Present || !status.UserHook {
		t.Fatalf("probed as %+v, want absent with the user hook seen", status)
	}
}

func TestParseVersion(t *testing.T) {
	cases := map[string]string{
		"rtk 1.0.1\n": "1.0.1",
		"rtk 2.3":     "2.3",
		"":            "",
		"rtk":         "",
		"tool 1.0.1":  "",
		"rtk 1 2":     "",
	}
	for in, want := range cases {
		if got := ParseVersion(in); got != want {
			t.Errorf("ParseVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHasUserHookRecognisesAnRTKHookOnly(t *testing.T) {
	cases := map[string]bool{
		`{"hooks":["rtk hook run"]}`:                        true,
		`{"hooks":["/usr/bin/rtk-rewrite.sh"]}`:             true,
		`{"hooks":["'/bin/herrscher' approve hook --rtk"]}`: false,
		`{"held":["rtk hook run"]}`:                         false,
		`{not json`:                                         false,
	}
	for body, want := range cases {
		if got := HasUserHook(writeSettings(t, t.TempDir(), body), t.TempDir()); got != want {
			t.Errorf("HasUserHook(%s) in the project = %v, want %v", body, got, want)
		}
		if got := HasUserHook(t.TempDir(), writeSettings(t, t.TempDir(), body)); got != want {
			t.Errorf("HasUserHook(%s) in the home = %v, want %v", body, got, want)
		}
	}
}

func TestPipeReturnsTheFilteredOutput(t *testing.T) {
	path := fakeRTK(t, `cat >/dev/null; echo filtered`)
	got, ok := Pipe(context.Background(), path, "rg", strings.NewReader("raw\n"))
	if !ok || string(got) != "filtered\n" {
		t.Fatalf("Pipe = %q, %v; want filtered, true", got, ok)
	}
}

func TestPipePassesTheInputAndTheFilterFlagToRTK(t *testing.T) {
	path := fakeRTK(t, `echo "$1 $2 $3"; cat`)
	got, ok := Pipe(context.Background(), path, "git-log", strings.NewReader("body\n"))
	if !ok || string(got) != "pipe -f git-log\nbody\n" {
		t.Fatalf("Pipe = %q, %v; want the argv and the input back", got, ok)
	}
}

func TestPipeFallsBackWhenRTKFails(t *testing.T) {
	path := fakeRTK(t, `cat >/dev/null; exit 1`)
	if got, ok := Pipe(context.Background(), path, "rg", strings.NewReader("raw")); ok {
		t.Fatalf("a failing rtk filtered to %q", got)
	}
}

func TestPipeFallsBackWhenTheBinaryIsMissing(t *testing.T) {
	if got, ok := Pipe(context.Background(), filepath.Join(t.TempDir(), "rtk"), "rg", strings.NewReader("raw")); ok {
		t.Fatalf("a missing binary filtered to %q", got)
	}
}

func TestPipeFallsBackWhenRTKAnswersTooLate(t *testing.T) {
	path := fakeRTK(t, `cat >/dev/null; sleep 30`)
	started := time.Now()
	if got, ok := Pipe(context.Background(), path, "rg", strings.NewReader("raw")); ok {
		t.Fatalf("a slow rtk filtered to %q", got)
	}
	if elapsed := time.Since(started); elapsed > 2*pipeWait+time.Second {
		t.Fatalf("Pipe waited %s, the bound is %s", elapsed, pipeWait)
	}
}

func TestPipeFallsBackWhenRTKAnswersOverTheCap(t *testing.T) {
	path := fakeRTK(t, `cat >/dev/null; head -c `+strconv.Itoa(maxPipeOutput+1)+` /dev/zero`)
	if got, ok := Pipe(context.Background(), path, "rg", strings.NewReader("raw")); ok {
		t.Fatalf("an oversized answer was kept: %d bytes", len(got))
	}
}

func TestPipeStopsWhenTheCallerCancels(t *testing.T) {
	path := fakeRTK(t, `cat >/dev/null; sleep 30`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := Pipe(ctx, path, "rg", strings.NewReader("raw")); ok {
		t.Fatal("a cancelled call filtered")
	}
}
