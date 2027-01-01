//go:build !windows

package host

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const (
	e2eProfile          = "herrscher-e2e-pro"
	absentHostProfile   = "herrscher-e2e-absent"
	userInstalledCLI    = "herrscher-e2e-cli"
	localSecretVariable = "HERRSCHER_E2E_LOCAL_SECRET"
	localSecretValue    = "stays-on-this-machine"
)

func remoteHome(ctx context.Context, t *testing.T, target string) string {
	t.Helper()
	out, err := captureOn(ctx, runner.SSH{Target: target}, "sh", "-c", `printf '%s' "$HOME"`)
	if err != nil {
		t.Fatalf("read the remote home: %v", err)
	}
	return out
}

func createRemoteProfile(ctx context.Context, t *testing.T, target, vendor string) string {
	t.Helper()
	dir, err := accounts.Store{Root: accounts.DefaultRoot(remoteHome(ctx, t, target))}.Dir(vendor, e2eProfile)
	if err != nil {
		t.Fatal(err)
	}
	bare := runner.SSH{Target: target}
	if _, err := captureOn(ctx, bare, "mkdir", "-p", "-m", "700", "--", dir); err != nil {
		t.Fatalf("create the remote profile: %v", err)
	}
	t.Cleanup(func() {
		_, err := captureOn(context.WithoutCancel(ctx), bare, "rm", "-rf", "--", dir)
		obs.LogCleanup(err)
	})
	return dir
}

func environmentRecordingScript(environment string) string {
	return "#!/bin/sh\nenv > \"" + environment + ".part\"\nmv \"" + environment + ".part\" \"" + environment + "\"\nexec sleep 300\n"
}

func TestE2ERemoteSessionRunsUnderTheAccountOfTheHost(t *testing.T) {
	target := e2eTarget(t)
	vendor := e2eBackend(t)
	t.Setenv(localSecretVariable, localSecretValue)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	layout := testRuntime(t)

	const instID = "e2eaccount"
	bare := runner.SSH{Target: target}
	host := provisionedE2EHost(ctx, t, target)
	profileDir := createRemoteProfile(ctx, t, target, vendor)

	store := state.NewState(t.TempDir() + "/state.json")
	if err := store.AddHost(host); err != nil {
		t.Fatal(err)
	}
	placer := placerOver(store, hostview.NewPlacement(store, testHostDialer(noMultiplexingLayout()), unknownVersion))
	placer.Local = worktree.NewWorktreer(clitext.NewMessages(), instID)
	if err := placer.CheckAccount(ctx, e2eHostName, vendor, e2eProfile); err != nil {
		t.Fatalf("an account set up on the host must be accepted, got %v", err)
	}
	if err := placer.CheckAccount(ctx, e2eHostName, vendor, absentHostProfile); !errors.Is(err, account.ErrAbsentThere) {
		t.Fatalf("an account missing on the host must be refused as missing, got %v", err)
	}

	work := remoteScratchDir(ctx, t, target)
	environment := work + "/environment"
	backend := work + "/backend"
	installRemoteScript(ctx, t, bare, backend, environmentRecordingScript(environment))
	holdLocalHub(ctx, t, layout, instID)
	sess := e2eSession(work, backend)
	sess.Vendor = vendor
	sess.Account = e2eProfile
	seen := startAndReadEnvironment(t, e2eSupervisor(ctx, t, layout, instID, host), sess, remoteFile(ctx, bare, environment))
	if !environmentCarries(seen, profileDir) {
		t.Fatalf("the CLI must run under the profile %s of the host, got the variables %q", profileDir, variableNames(seen))
	}
	if strings.Contains(seen, localSecretValue) {
		t.Fatal("a variable of this machine reached the CLI of the host")
	}
}

func TestE2ERemoteSessionFindsACLIOfTheUserInstall(t *testing.T) {
	target := e2eTarget(t)
	vendor := e2eBackend(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	layout := testRuntime(t)

	const instID = "e2euserbin"
	bare := runner.SSH{Target: target}
	host := provisionedE2EHost(ctx, t, target)
	work := remoteScratchDir(ctx, t, target)
	environment := work + "/environment"
	userBin := remoteHome(ctx, t, target) + "/.local/bin"
	if _, err := captureOn(ctx, bare, "mkdir", "-p", "--", userBin); err != nil {
		t.Fatalf("create the user bin directory: %v", err)
	}
	if path, err := captureOn(ctx, bare, "printenv", "PATH"); err != nil || strings.Contains(path, userBin) {
		t.Fatalf("the ssh target must not already reach %s, or this trial proves nothing: PATH %q, err %v", userBin, path, err)
	}
	installed := userBin + "/" + userInstalledCLI
	installRemoteScript(ctx, t, bare, installed, environmentRecordingScript(environment))
	t.Cleanup(func() {
		_, err := captureOn(context.WithoutCancel(ctx), bare, "rm", "-f", "--", installed)
		obs.LogCleanup(err)
	})
	holdLocalHub(ctx, t, layout, instID)
	sess := e2eSession(work, userInstalledCLI)
	sess.Vendor = vendor
	startAndReadEnvironment(t, e2eSupervisor(ctx, t, layout, instID, host), sess, remoteFile(ctx, bare, environment))
}

func remoteFile(ctx context.Context, run runner.SSH, path string) func() (string, error) {
	return func() (string, error) { return captureOn(ctx, run, "cat", "--", path) }
}

func localFile(path string) func() (string, error) {
	return func() (string, error) {
		content, err := os.ReadFile(path)
		return string(content), err
	}
}

func TestE2ELocalSessionRunsUnderTheAccountOfThisMachine(t *testing.T) {
	e2eTarget(t)
	vendor := e2eBackend(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	work := t.TempDir()
	bin := builtHerrscher(ctx, t, work)
	home := t.TempDir()
	t.Setenv("HOME", home)
	profileDir, err := accounts.Store{Root: accounts.DefaultRoot(home)}.Create(vendor, e2eProfile)
	if err != nil {
		t.Fatal(err)
	}
	environment := filepath.Join(work, "environment")
	backend := filepath.Join(work, "backend")
	if err := os.WriteFile(backend, []byte(environmentRecordingScript(environment)), 0o700); err != nil {
		t.Fatal(err)
	}

	const instID = "e2elocalaccount"
	layout := testRuntime(t)
	sup := supervisor.New(ctx, supervisor.Needs{Bin: bin, Layout: layout, InstanceID: instID})
	holdLocalHub(ctx, t, layout, instID)
	sess := e2eSession(work, backend)
	sess.Host = ""
	sess.Vendor = vendor
	sess.Account = e2eProfile
	seen := startAndReadEnvironment(t, sup, sess, localFile(environment))
	if !environmentCarries(seen, profileDir) {
		t.Fatalf("the CLI must run under the profile %s of this machine, got the variables %q", profileDir, variableNames(seen))
	}
}

func builtHerrscher(ctx context.Context, t *testing.T, dir string) string {
	t.Helper()
	bin := filepath.Join(dir, "herrscher")
	build := exec.CommandContext(ctx, "go", "build", "-o", bin, ".")
	build.Dir = sourceRoot(t)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build herrscher: %v\n%s", err, out)
	}
	return bin
}

func startAndReadEnvironment(t *testing.T, sup *supervisor.Supervisor, sess state.Session, read func() (string, error)) string {
	t.Helper()
	started := time.Now()
	sup.Start(sessionstore.Supervised(sess))
	t.Cleanup(func() { obs.LogCleanup(sup.Stop(e2eSessionName)) })
	var seen string
	awaitRemote(t, "the CLI to start", func() bool {
		out, err := read()
		seen = out
		return err == nil && seen != ""
	})
	t.Logf("the CLI started %s after the session", time.Since(started).Round(time.Millisecond))
	return seen
}

func environmentCarries(environment, value string) bool {
	for entry := range strings.Lines(environment) {
		if _, carried, found := strings.Cut(strings.TrimSpace(entry), "="); found && carried == value {
			return true
		}
	}
	return false
}

func variableNames(environment string) []string {
	var names []string
	for entry := range strings.Lines(environment) {
		name, _, _ := strings.Cut(entry, "=")
		names = append(names, strings.TrimSpace(name))
	}
	return names
}
