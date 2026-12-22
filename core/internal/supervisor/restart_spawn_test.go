package supervisor

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestRestartWithinSpawnsTheBridgeWithTheNewAccountAndToken(t *testing.T) {
	spawns := filepath.Join(t.TempDir(), "spawns")
	bin := filepath.Join(t.TempDir(), "bridge")
	script := "#!/bin/sh\necho \"$@\" >> " + spawns + "\nexec sleep 30\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	sup := NewSupervisor(context.Background(), bin, testLayout(t), nil)
	t.Cleanup(func() {
		if err := sup.Stop("alpha"); err != nil {
			t.Error(err)
		}
	})

	first := state.Session{Name: "alpha", ChannelID: "c", Cmd: "run", Vendor: "testbackend", Account: "perso", ResumeToken: "tok"}
	if err := sup.StartWithin(first, time.Second); err != nil {
		t.Fatal(err)
	}
	waitForSpawns(t, spawns, 1)
	second := first
	second.Account = "pro"
	second.ResumeToken = "carried"
	if err := sup.RestartWithin(second, time.Second); err != nil {
		t.Fatal(err)
	}

	lines := waitForSpawns(t, spawns, 2)
	if !strings.Contains(lines[0], "--account perso") || !strings.Contains(lines[0], "--resume tok") {
		t.Fatalf("first spawn = %q, want the original account and token", lines[0])
	}
	if !strings.Contains(lines[1], "--account pro") || !strings.Contains(lines[1], "--resume carried") {
		t.Fatalf("second spawn = %q, want the new account and carried token", lines[1])
	}
}

func waitForSpawns(t *testing.T, path string, want int) []string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		raw, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		var lines []string
		for _, line := range strings.Split(string(raw), "\n") {
			if line != "" {
				lines = append(lines, line)
			}
		}
		if len(lines) >= want || time.Now().After(deadline) {
			if len(lines) < want {
				t.Fatalf("spawns = %q, want %d", lines, want)
			}
			return lines
		}
		time.Sleep(20 * time.Millisecond)
	}
}
