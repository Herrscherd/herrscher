//go:build !windows

package host

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const (
	hostProfile         = "herrscher-e2e-pro"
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
	dir, err := accounts.Store{Root: accounts.DefaultRoot(remoteHome(ctx, t, target))}.Dir(vendor, hostProfile)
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
	placer := placerOver(store, newPlacement(store, testHostDialer(noMultiplexingLayout()), unknownVersion))
	placer.local = worktree.NewWorktreer(clitext.NewMessages(), instID)
	if err := placer.CheckAccount(ctx, e2eHostName, vendor, hostProfile); err != nil {
		t.Fatalf("an account set up on the host must be accepted, got %v", err)
	}
	if err := placer.CheckAccount(ctx, e2eHostName, vendor, absentHostProfile); !errors.Is(err, errRemoteProfileAbsent) {
		t.Fatalf("an account missing on the host must be refused as missing, got %v", err)
	}

	work := remoteScratchDir(ctx, t, target)
	environment := work + "/environment"
	backend := work + "/backend"
	installRemoteScript(ctx, t, bare, backend, environmentRecordingScript(environment))
	holdLocalHub(ctx, t, layout, instID)
	sess := e2eSession(work, backend)
	sess.Vendor = vendor
	sess.Account = hostProfile
	seen := startAndReadEnvironment(ctx, t, e2eSupervisor(ctx, t, layout, instID, host), sess, bare, environment)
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
	installed := userBin + "/" + userInstalledCLI
	installRemoteScript(ctx, t, bare, installed, environmentRecordingScript(environment))
	t.Cleanup(func() {
		_, err := captureOn(context.WithoutCancel(ctx), bare, "rm", "-f", "--", installed)
		obs.LogCleanup(err)
	})
	holdLocalHub(ctx, t, layout, instID)
	sess := e2eSession(work, userInstalledCLI)
	sess.Vendor = vendor
	startAndReadEnvironment(ctx, t, e2eSupervisor(ctx, t, layout, instID, host), sess, bare, environment)
}

func startAndReadEnvironment(ctx context.Context, t *testing.T, sup *supervisor.Supervisor, sess state.Session, bare runner.SSH, environment string) string {
	t.Helper()
	started := time.Now()
	sup.Start(sess)
	t.Cleanup(func() { obs.LogCleanup(sup.Stop(e2eSessionName)) })
	var seen string
	awaitRemote(t, "the CLI of the host to start", func() bool {
		out, err := captureOn(ctx, bare, "cat", "--", environment)
		seen = out
		return err == nil && seen != ""
	})
	t.Logf("the remote CLI started %s after the session", time.Since(started).Round(time.Millisecond))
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
