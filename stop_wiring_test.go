//go:build unix

package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func isolatedRuntimeRoot(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(os.TempDir(), "hs"+strconv.FormatInt(time.Now().UnixNano(), 10))
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	return dir
}

func serveChild(t *testing.T) (*exec.Cmd, *bufio.Scanner) {
	t.Helper()
	child, lines, _ := serveChildWith(t, nil, nil, "")
	return child, lines
}

func serveChildWith(t *testing.T, envContent, stateContent []byte, instanceFlag string) (*exec.Cmd, *bufio.Scanner, string) {
	t.Helper()
	runtimeRoot := isolatedRuntimeRoot(t)
	dir := t.TempDir()
	envFile := filepath.Join(dir, "herrscher.env")
	if err := os.WriteFile(envFile, envContent, 0o600); err != nil {
		t.Fatal(err)
	}
	stateDir := filepath.Join(dir, "state")
	statePath := filepath.Join(stateDir, "state.json")
	if stateContent != nil {
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(statePath, stateContent, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	logs, logsWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := logs.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	child := exec.CommandContext(t.Context(), os.Args[0])
	child.Dir = dir
	child.Stderr = logsWriter
	child.Env = []string{
		reexecMarker + "=serve",
		serveEnvFileKey + "=" + envFile,
		"HOME=" + dir,
		"HERRSCHER_STATE_DIR=" + stateDir,
		testRuntimeRootKey + "=" + runtimeRoot,
		"PATH=" + os.Getenv("PATH"),
		serveInstanceFlagKey + "=" + instanceFlag,
	}
	startErr := child.Start()
	if closeErr := logsWriter.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if startErr != nil {
		t.Fatal(startErr)
	}
	return child, bufio.NewScanner(logs), statePath
}

func exitCodeAfter(t *testing.T, sig os.Signal) int {
	t.Helper()
	child, lines := serveChild(t)
	return stopOnceUp(t, child, lines, sig)
}

func stopOnceUp(t *testing.T, child *exec.Cmd, lines *bufio.Scanner, sig os.Signal) int {
	t.Helper()
	up := false
	var seen []string
	for !up && lines.Scan() {
		seen = append(seen, lines.Text())
		up = strings.Contains(lines.Text(), "hub up")
	}
	if !up {
		t.Fatalf("serve never reported the hub up: %v\n%s", lines.Err(), strings.Join(seen, "\n"))
	}
	if err := child.Process.Signal(sig); err != nil {
		t.Fatal(err)
	}
	for lines.Scan() {
	}
	err := child.Wait()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0
}

func TestServeStoppedByTerminateExitsCleanly(t *testing.T) {
	if code := exitCodeAfter(t, syscall.SIGTERM); code != 0 {
		t.Fatalf("serve stopped by SIGTERM exited %d, want 0", code)
	}
}

func TestServeStoppedByInterruptExitsAsInterrupted(t *testing.T) {
	if code := exitCodeAfter(t, os.Interrupt); code != exitInterrupted {
		t.Fatalf("serve stopped by an interrupt exited %d, want %d", code, exitInterrupted)
	}
}

func TestServeMigratesAnOldStateUnderTheInstanceIDOfItsEnvFile(t *testing.T) {
	if got := migratedInstanceID(t, ""); got != "work" {
		t.Fatalf("state after serve records the id %q, want work from the env file", got)
	}
}

func TestServeMigratesAnOldStateUnderItsInstanceFlagOverTheEnvFile(t *testing.T) {
	if got := migratedInstanceID(t, "flagged"); got != "flagged" {
		t.Fatalf("state after serve -instance flagged records the id %q, want the flag to win over the env file", got)
	}
}

func migratedInstanceID(t *testing.T, instanceFlag string) string {
	t.Helper()
	format0 := []byte(`{"home": {"id": "h", "type": "category"}, "sessions": []}`)
	child, lines, statePath := serveChildWith(t, []byte("HERRSCHER_INSTANCE_ID=work\n"), format0, instanceFlag)
	if code := stopOnceUp(t, child, lines, syscall.SIGTERM); code != 0 {
		t.Fatalf("serve exited %d, want 0", code)
	}
	data, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	var migrated struct {
		Format     int    `json:"format"`
		InstanceID string `json:"instanceID"`
	}
	if err := json.Unmarshal(data, &migrated); err != nil {
		t.Fatal(err)
	}
	if migrated.Format == 0 {
		t.Fatalf("state after serve is still format 0:\n%s", data)
	}
	return migrated.InstanceID
}
