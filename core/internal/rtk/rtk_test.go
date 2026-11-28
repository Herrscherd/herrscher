package rtk

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func fakeRTK(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), Binary)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatalf("write fake rtk: %v", err)
	}
	return path
}

func writeSettings(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	return path
}

func absentLook(string) (string, error) { return "", errors.New("not found") }

func TestProbeAbsentWhenNotOnPath(t *testing.T) {
	status := Probe(context.Background(), absentLook)
	if status.Present || status.Version != "" || status.UserHook {
		t.Fatalf("absent rtk probed as %+v", status)
	}
}

func TestProbeReadsTheVersionOfTheBinaryFound(t *testing.T) {
	path := fakeRTK(t, `echo "rtk 1.0.1"`)
	status := Probe(context.Background(), func(string) (string, error) { return path, nil })
	if !status.Present || status.Version != "1.0.1" {
		t.Fatalf("probed as %+v, want present at 1.0.1", status)
	}
}

func TestProbeKeepsPresenceWhenVersionIsUnreadable(t *testing.T) {
	path := fakeRTK(t, `echo "something else"; exit 1`)
	status := Probe(context.Background(), func(string) (string, error) { return path, nil })
	if !status.Present || status.Version != "" {
		t.Fatalf("probed as %+v, want present with no version", status)
	}
}

func TestProbeSeesTheUserHookWhenRTKIsAbsent(t *testing.T) {
	settings := writeSettings(t, `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"rtk hook claude"}]}]}}`)
	status := Probe(context.Background(), absentLook, settings)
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
		`{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"command":"rtk hook claude"}]}]}}`:                  true,
		`{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"command":"/usr/bin/rtk-rewrite.sh"}]}]}}`:          true,
		`{"hooks":{"PreToolUse":[{"matcher":"*","hooks":[{"command":"'/bin/herrscher' approve hook --rtk"}]}]}}`: false,
		`{"hooks":{"PostToolUse":[{"matcher":"Bash","hooks":[{"command":"rtk hook claude"}]}]}}`:                 false,
		`{"permissions":{"allow":["Bash(rtk *)"]}}`:                                                              false,
		`{not json`: false,
	}
	for body, want := range cases {
		if got := HasUserHook(writeSettings(t, body)); got != want {
			t.Errorf("HasUserHook(%s) = %v, want %v", body, got, want)
		}
	}
}

func TestHasUserHookIsFalseWithoutFiles(t *testing.T) {
	if HasUserHook(filepath.Join(t.TempDir(), "missing.json")) {
		t.Fatal("a missing settings file reported a user hook")
	}
}

func TestPipeReturnsTheFilteredOutput(t *testing.T) {
	path := fakeRTK(t, `cat >/dev/null; echo filtered`)
	got, ok := Pipe(context.Background(), path, "rg", []byte("raw\n"))
	if !ok || string(got) != "filtered\n" {
		t.Fatalf("Pipe = %q, %v; want filtered, true", got, ok)
	}
}

func TestPipePassesTheInputAndTheFilterFlagToRTK(t *testing.T) {
	path := fakeRTK(t, `echo "$1 $2 $3"; cat`)
	got, ok := Pipe(context.Background(), path, "git-log", []byte("body\n"))
	if !ok || string(got) != "pipe -f git-log\nbody\n" {
		t.Fatalf("Pipe = %q, %v; want the argv and the input back", got, ok)
	}
}

func TestPipeFallsBackWhenRTKFails(t *testing.T) {
	path := fakeRTK(t, `cat >/dev/null; exit 1`)
	if got, ok := Pipe(context.Background(), path, "rg", []byte("raw")); ok {
		t.Fatalf("a failing rtk filtered to %q", got)
	}
}

func TestPipeFallsBackWhenTheBinaryIsMissing(t *testing.T) {
	if got, ok := Pipe(context.Background(), filepath.Join(t.TempDir(), "rtk"), "rg", []byte("raw")); ok {
		t.Fatalf("a missing binary filtered to %q", got)
	}
}

func TestPipeFallsBackWhenRTKAnswersTooLate(t *testing.T) {
	path := fakeRTK(t, `cat >/dev/null; sleep 30`)
	started := time.Now()
	if got, ok := Pipe(context.Background(), path, "rg", []byte("raw")); ok {
		t.Fatalf("a slow rtk filtered to %q", got)
	}
	if elapsed := time.Since(started); elapsed > 2*pipeWait+time.Second {
		t.Fatalf("Pipe waited %s, the bound is %s", elapsed, pipeWait)
	}
}

func TestPipeFallsBackWhenRTKAnswersOverTheCap(t *testing.T) {
	path := fakeRTK(t, `cat >/dev/null; head -c `+strconv.Itoa(maxPipeOutput+1)+` /dev/zero`)
	if got, ok := Pipe(context.Background(), path, "rg", []byte("raw")); ok {
		t.Fatalf("an oversized answer was kept: %d bytes", len(got))
	}
}

func TestPipeKillsTheWholeGroupOnTimeout(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	path := fakeRTK(t, `cat >/dev/null; sleep 30 & echo $! > `+pidFile+`; wait`)
	if _, ok := Pipe(context.Background(), path, "rg", []byte("raw")); ok {
		t.Fatal("a slow rtk filtered")
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("the fake rtk did not start its grandchild: %v", err)
	}
	pid, err := strconv.Atoi(string(bytes.TrimSpace(raw)))
	if err != nil {
		t.Fatalf("grandchild pid %q: %v", raw, err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			t.Fatalf("grandchild %d survived the timeout of its rtk", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPipeStopsWhenTheCallerCancels(t *testing.T) {
	path := fakeRTK(t, `cat >/dev/null; sleep 30`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := Pipe(ctx, path, "rg", []byte("raw")); ok {
		t.Fatal("a cancelled call filtered")
	}
}

func TestSettingsPathsCoverTheProjectAndTheHome(t *testing.T) {
	got := strings.Join(SettingsPaths("/work/agent", "/home/op"), " ")
	want := "/work/agent/.claude/settings.json /work/agent/.claude/settings.local.json /home/op/.claude/settings.json"
	if got != want {
		t.Fatalf("SettingsPaths = %q, want %q", got, want)
	}
}
