//go:build !windows

package host

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/service"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

const (
	forwardConfirmTimeout = 30 * time.Second
	accountProbeTimeout   = 30 * time.Second
)

func e2eTarget(t *testing.T) string {
	t.Helper()
	target := os.Getenv("HERRSCHER_E2E_SSH")
	if target == "" {
		t.Skip("set HERRSCHER_E2E_SSH=<ssh target> to run the remote end-to-end test")
	}
	refuseThisAccount(t, target)
	return target
}

func e2eBackend(t *testing.T) string {
	t.Helper()
	kind := os.Getenv("HERRSCHER_E2E_BACKEND")
	if kind == "" {
		t.Fatal("set HERRSCHER_E2E_BACKEND to the kind of a backend installed in herrscher that keeps conversations")
	}
	if _, declared := declaration.Of(kind); !declared {
		backendfixture.DeclareOwning(&contracts.Default, kind)
	}
	return kind
}

func refuseThisAccount(t *testing.T, target string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), accountProbeTimeout)
	defer cancel()
	remote := remoteAccount(ctx, t, target)
	dedicated := dedicatedEscape(os.Getenv)
	switch refusalOf(sshHostname(t, target), localAccount(), remote, dedicated) {
	case loopbackAccount, sameMachineAccount:
		t.Fatalf("HERRSCHER_E2E_SSH=%s is the account running these tests (uid %d on this machine); the remote tests would write the production runtime directory of that account. Point it at another account, or run under CI runner with %s=1 on a runner whose runtime directory belongs to the tests", target, remote.uid, dedicatedTargetVar)
	case allowedAccount:
	case unreadableAccount:
		t.Fatalf("HERRSCHER_E2E_SSH=%s: the machine identity could not be read on this machine or on the target (uid %d on both sides), so the tests cannot tell whether they share a machine with it. The DEDICATED escape (%s=1) only applies under CI runner (%s=true)", target, remote.uid, dedicatedTargetVar, ciRunnerVar)
	}
}

func remoteAccount(ctx context.Context, t *testing.T, target string) sshAccount {
	t.Helper()
	uidText, err := capture(ctx, runner.SSH{Target: target}, "id", "-u")
	if err != nil {
		t.Fatalf("read the uid of %s: %v", target, err)
	}
	uid, err := strconv.Atoi(strings.TrimSpace(uidText))
	if err != nil {
		t.Fatalf("the uid of %s is not a number: %q", target, uidText)
	}
	machine, err := capture(ctx, runner.SSH{Target: target}, "sh", "-c", remoteMachineIDScript)
	if err != nil {
		machine = ""
	}
	return sshAccount{uid: uid, machineID: strings.TrimSpace(machine)}
}

func sourceRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(filepath.Dir(wd))
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("cannot find the module root from %s: %v", wd, err)
	}
	return root
}

func TestE2ERemoteProvisionAndWorktree(t *testing.T) {
	target := e2eTarget(t)
	ctx := context.Background()
	src := sourceRoot(t)

	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetSource(src); err != nil {
		t.Fatal(err)
	}
	local := t.TempDir()
	if err := st.SetWorkspace(local); err != nil {
		t.Fatal(err)
	}

	provisioned := provisionE2EHost(ctx, t, st, target, src)
	initE2EProject(t, local)

	p := newHostPlacer(newHostMessages(), clitext.NewMessages(), testLanguage(), io.Discard, st, noMultiplexingLayout(), "e2e", nil, func() string { return service.SourceVersion(ctx, src) }, agent.Workspaces{})
	repo := provisioned.Workspace + "/app"
	t.Cleanup(func() {
		_, rmErr := capture(context.Background(), runnerForTest(t, provisioned), "rm", "-rf", repo)
		logCleanup(rmErr)
	})
	assertProjectEnsuredTwice(ctx, t, p, repo)

	wt, err := p.Worktrees("e2e")
	if err != nil {
		t.Fatal(err)
	}
	path := createE2EWorktree(ctx, t, wt, repo)
	defer func() { logCleanup(wt.RemoveAt(ctx, repo, path, true)) }()

	assertE2EMaterialized(ctx, t, p, st, provisioned, path)
	removeE2EWorktree(ctx, t, wt, provisioned, repo, path)
}

func e2eHost(ctx context.Context, t *testing.T, target, workspace string) state.Host {
	t.Helper()
	key, err := runner.ScanHostKey(ctx, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	pinned := filepath.Join(t.TempDir(), "pinned.known_hosts")
	if err := runner.PinHostKey(pinned, key); err != nil {
		t.Fatal(err)
	}
	return state.Host{AllProjects: true, Name: "e2e", SSH: target, Workspace: workspace, HostKey: key.Fingerprint, KnownHosts: pinned}
}

func provisionE2EHost(ctx context.Context, t *testing.T, st *state.State, target, src string) state.Host {
	t.Helper()
	h := e2eHost(ctx, t, target, remoteWorkspace(ctx, t, target))
	provisioned, err := provisionHost(ctx, newHostMessages(), clitext.NewMessages(), fixedLanguageSource(i18n.English), runnerForTest(t, h), h, src)
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	if provisioned.Bin == "" || provisioned.Version != service.SourceVersion(ctx, src) {
		t.Fatalf("provisioning must record the binary and the version it put there, got %+v", provisioned)
	}
	if putErr := st.AddHost(provisioned); putErr != nil {
		t.Fatal(putErr)
	}
	rep := checkHost(ctx, runnerForTest(t, provisioned), provisioned, service.SourceVersion(ctx, src), checkNotes{messages: clitext.NewMessages(), lang: i18n.English})
	if !rep.Reachable || !flagTrue(rep.Workspace) || !flagTrue(rep.Git) || rep.Drift {
		t.Fatalf("a freshly provisioned host must check clean, got %+v", rep)
	}
	return provisioned
}

func initE2EProject(t *testing.T, local string) {
	t.Helper()
	origin := filepath.Join(t.TempDir(), "origin.git")
	mustGit(t, "", "init", "-q", "--bare", origin)
	project := filepath.Join(local, "app")
	mustGit(t, "", "init", "-q", project)
	mustGit(t, project, "config", "user.email", "e2e@test")
	mustGit(t, project, "config", "user.name", "e2e")
	if writeErr := os.WriteFile(filepath.Join(project, "README.md"), []byte("e2e\n"), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	mustGit(t, project, "add", "-A")
	mustGit(t, project, "commit", "-qm", "init")
	mustGit(t, project, "remote", "add", "origin", origin)
	mustGit(t, project, "push", "-q", "origin", "HEAD:master")
}

func assertProjectEnsuredTwice(ctx context.Context, t *testing.T, p hostPlacer, repo string) {
	t.Helper()
	if ensureErr := p.EnsureProject(ctx, "e2e", "app", repo); ensureErr != nil {
		t.Fatalf("clone onto the host: %v", ensureErr)
	}
	if ensureErr := p.EnsureProject(ctx, "e2e", "app", repo); ensureErr != nil {
		t.Fatalf("re-ensure: %v", ensureErr)
	}
}

func createE2EWorktree(ctx context.Context, t *testing.T, wt manager.Worktrees, repo string) string {
	t.Helper()
	if wt.PreExisting(ctx, repo, "demo") {
		t.Fatal("nothing has been created yet")
	}
	checkout, err := wt.Checkout(ctx, repo, "demo", "")
	if err != nil {
		t.Fatalf("remote worktree create: %v", err)
	}
	path := checkout.Path
	if path == "" {
		t.Fatal("a cloned repo must yield a worktree, not the shared fallback")
	}
	if !wt.PreExisting(ctx, repo, "demo") {
		t.Fatal("the worktree just created must read as pre-existing")
	}
	return path
}

func assertE2EMaterialized(ctx context.Context, t *testing.T, p hostPlacer, st *state.State, provisioned state.Host, path string) {
	t.Helper()
	a, err := agent.NewStore(t.TempDir()).Create(agent.CreateSpec{Name: "e2e", Soul: "# E2E\n"})
	if err != nil {
		t.Fatal(err)
	}
	a.Backend = backendfixture.Kind
	a.MCPSource = noMCPRegistry()
	if materializeErr := p.Materialize(ctx, "e2e", a, path); materializeErr != nil {
		t.Fatalf("materialize on the host: %v", materializeErr)
	}
	raw, err := capture(ctx, runnerForTest(t, provisioned), "cat", path+"/"+backendfixture.WorkspaceFile)
	if err != nil {
		t.Fatalf("read the materialized workspace: %v", err)
	}
	var document backendfixture.Workspace
	if err := json.Unmarshal([]byte(raw), &document); err != nil {
		t.Fatalf("the materialized workspace is not its document: %v", err)
	}
	if !strings.Contains(document.Persona, "# E2E") {
		t.Fatalf("the agent's soul must land in the remote worktree, got %q", document.Persona)
	}
	h, ok := st.FindHost("e2e")
	if !ok {
		t.Fatal("the host we just provisioned must be findable")
	}
	if len(document.Hooks) != 1 || document.Hooks[0].Command[0] != h.Bin {
		t.Fatalf("the hook must invoke the host's own herrscher (%s), got %+v", h.Bin, document.Hooks)
	}
}

func removeE2EWorktree(ctx context.Context, t *testing.T, wt manager.Worktrees, provisioned state.Host, repo, path string) {
	t.Helper()
	if err := wt.RemoveAt(ctx, repo, path, true); err != nil {
		t.Fatalf("remote worktree remove: %v", err)
	}
	if _, err := capture(ctx, runnerForTest(t, provisioned), "test", "-d", path); err == nil {
		t.Fatal("remove must take the directory with it")
	}
}

func remoteSocketDir(ctx context.Context, t *testing.T, target string) string {
	t.Helper()
	removeRemoteRuntimeDirOnExitIfCreated(ctx, t, target)
	dir, err := runner.RemoteRuntimeDir(ctx, runner.SSH{Target: target})
	if err != nil {
		t.Fatalf("remote runtime dir: %v", err)
	}
	return dir
}

func removeRemoteRuntimeDirOnExitIfCreated(ctx context.Context, t *testing.T, target string) {
	t.Helper()
	dir := expectedRemoteRuntimeDir(ctx, t, target)
	presence, err := capture(ctx, runner.SSH{Target: target}, "sh", "-c", `if [ -e "$1" ]; then echo present; else echo absent; fi`, "sh", dir)
	if err != nil {
		t.Fatalf("probe the remote runtime dir: %v", err)
	}
	if strings.TrimSpace(presence) != "absent" || !dedicatedEscape(os.Getenv) {
		return
	}
	t.Cleanup(func() {
		reportRemoteRuntimeDirLeft(context.WithoutCancel(ctx), t, target, dir)
	})
}

func reportRemoteRuntimeDirLeft(ctx context.Context, t *testing.T, target, dir string) {
	t.Helper()
	_, rmErr := capture(ctx, runner.SSH{Target: target}, "rmdir", "--", dir)
	if rmErr == nil {
		return
	}
	left, lsErr := capture(ctx, runner.SSH{Target: target}, "ls", "-A", dir)
	if lsErr != nil {
		logCleanup(rmErr)
		return
	}
	t.Errorf("the remote runtime dir %s was not removed (%v); entries left: %q", dir, rmErr, strings.Fields(left))
}

const dedicatedTargetVar = "HERRSCHER_E2E_DEDICATED"

func remoteSocketRemovalArgv(path string) []string {
	return []string{"sh", "-c", `if [ -S "$1" ]; then rm -f -- "$1"; fi`, "sh", path}
}

func TestE2ERemoteRuntimeDirIsPrivateAndPerUser(t *testing.T) {
	target := e2eTarget(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := remoteSocketDir(ctx, t, target)
	uid, err := capture(ctx, runner.SSH{Target: target}, "id", "-u")
	if err != nil {
		t.Fatal(err)
	}
	if want := expectedRemoteRuntimeDir(ctx, t, target); dir != want {
		t.Fatalf("remote runtime dir = %q, want %q", dir, want)
	}
	stat, err := capture(ctx, runner.SSH{Target: target}, "stat", "-c", "%a %u", dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(stat), "700 "+strings.TrimSpace(uid); got != want {
		t.Fatalf("remote runtime dir mode and owner = %q, want %q", got, want)
	}
}

func TestE2ERemoteCommandSocketForward(t *testing.T) {
	target := e2eTarget(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	src := sourceRoot(t)
	layout := testRuntime(t)

	h := e2eHost(ctx, t, target, remoteWorkspace(ctx, t, target))
	provisioned, err := provisionHost(ctx, newHostMessages(), clitext.NewMessages(), fixedLanguageSource(i18n.English), runnerForTest(t, h), h, src)
	if err != nil {
		t.Fatalf("provision: %v", err)
	}

	const instID = "e2efwd"
	local := layout.Socket("herrscher-e2e-daemon.sock")
	remote := control.RemoteCommandSocketPath(remoteSocketDir(ctx, t, target), instID, "e2e-session")
	serveTestCommandSocket(ctx, t, layout, local, &fakeDispatcher{out: "reached the daemon"}, defaultCommandReadTimeout)

	removeRemoteSocketOnExit(t, target, remote)
	run := runner.SSH{Target: target, Forwards: []runner.Forward{{Remote: remote, Local: local}}}
	if prep := run.ClearForwards(ctx); prep != nil {
		logCleanup(prep.Run())
	}
	remoteState, err := capture(ctx, runnerForTest(t, provisioned), "mktemp", "-d")
	if err != nil {
		t.Fatal(err)
	}
	out, err := capture(ctx, run, "env",
		"HERRSCHER_INSTANCE_ID="+instID,
		"TMPDIR=/tmp",
		control.CommandSocketVar+"="+remote,
		"HERRSCHER_STATE_DIR="+strings.TrimSpace(remoteState),
		provisioned.Bin, "e2e-ping")
	if err != nil {
		t.Fatalf("the far side could not reach this daemon: %v", err)
	}
	if !strings.Contains(out, "reached the daemon") {
		t.Fatalf("the forwarded socket must carry the daemon's answer, got %q", out)
	}
}

func TestE2ETwoSessionsReachTheDaemonAtOnce(t *testing.T) {
	target := e2eTarget(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	layout := testRuntime(t)

	h := e2eHost(ctx, t, target, remoteWorkspace(ctx, t, target))
	provisioned, err := provisionHost(ctx, newHostMessages(), clitext.NewMessages(), fixedLanguageSource(i18n.English), runnerForTest(t, h), h, sourceRoot(t))
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	remoteState, err := capture(ctx, runnerForTest(t, provisioned), "mktemp", "-d")
	if err != nil {
		t.Fatal(err)
	}

	local := layout.Socket("herrscher-e2e-two.sock")
	serveTestCommandSocket(ctx, t, layout, local, &fakeDispatcher{out: "reached the daemon"}, defaultCommandReadTimeout)

	sessions := []string{"e2e-one", "e2e-two"}
	dir := remoteSocketDir(ctx, t, target)
	for _, name := range sessions {
		remote := control.RemoteCommandSocketPath(dir, "", name)
		removeRemoteSocketOnExit(t, target, remote)
		run := runner.SSH{Target: target, Forwards: []runner.Forward{{Remote: remote, Local: local}}}
		if prep := run.ClearForwards(ctx); prep != nil {
			logCleanup(prep.Run())
		}
		holdForward(ctx, t, run, remote)
	}
	plain := runner.SSH{Target: target}
	for _, name := range sessions {
		remote := control.RemoteCommandSocketPath(dir, "", name)
		out, err := capture(ctx, plain, "env",
			"TMPDIR=/tmp",
			control.CommandSocketVar+"="+remote,
			"HERRSCHER_STATE_DIR="+strings.TrimSpace(remoteState),
			provisioned.Bin, "e2e-ping")
		if err != nil {
			t.Fatalf("session %s could not reach the daemon while the other was running: %v", name, err)
		}
		if !strings.Contains(out, "reached the daemon") {
			t.Fatalf("session %s got %q", name, out)
		}
	}
}

func TestE2EProxyCommandRoundTripsOverSSH(t *testing.T) {
	target := e2eTarget(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	layout := testRuntime(t)

	h := e2eHost(ctx, t, target, remoteWorkspace(ctx, t, target))
	provisioned, err := provisionHost(ctx, newHostMessages(), clitext.NewMessages(), fixedLanguageSource(i18n.English), runnerForTest(t, h), h, sourceRoot(t))
	if err != nil {
		t.Fatalf("provision: %v", err)
	}

	local := layout.Socket("herrscher-e2e-proxy.sock")
	serveTestCommandSocket(ctx, t, layout, local, &fakeDispatcher{out: "reached the daemon"}, defaultCommandReadTimeout)
	remote := runtimedir.Name(remoteSocketDir(ctx, t, target), "herrscher-command-"+e2eProxyInstance)
	removeRemoteSocketOnExit(t, target, remote)
	run := runner.SSH{Target: target, Forwards: []runner.Forward{{Remote: remote, Local: local}}}
	if prep := run.ClearForwards(ctx); prep != nil {
		logCleanup(prep.Run())
	}
	holdForward(ctx, t, run, remote)

	conn, err := DialProxy(ctx, target, remoteProxyWithInstance(ctx, t, target, provisioned.Bin), ProxyCommand)
	if err != nil {
		t.Fatal(err)
	}
	if _, writeErr := io.WriteString(conn, `{"argv":["e2e-ping"],"lang":"en"}`+"\n"); writeErr != nil {
		t.Fatal(writeErr)
	}
	if closeErr := conn.CloseWrite(); closeErr != nil {
		t.Fatal(closeErr)
	}
	answer, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatalf("read the answer through the remote proxy: %v, stderr %q", err, conn.Stderr())
	}
	if !strings.Contains(answer, "reached the daemon") {
		t.Fatalf("the proxied command must carry the daemon's answer, got %q", answer)
	}
	if closeErr := conn.Close(); closeErr != nil {
		t.Fatalf("Close = %v, want nil when the remote proxy returns, stderr %q", closeErr, conn.Stderr())
	}
}

const e2eProxyInstance = "e2e-proxy"

func remoteProxyWithInstance(ctx context.Context, t *testing.T, target, bin string) string {
	t.Helper()
	run := runner.SSH{Target: target}
	script := `d=$(mktemp -d) && mkdir "$d/state" && printf '#!/bin/sh\nHERRSCHER_STATE_DIR="%s" HERRSCHER_INSTANCE_ID="%s" exec "%s" "$@"\n' "$d/state" "$1" "$2" > "$d/herrscher" && chmod 700 "$d/herrscher" && echo "$d"`
	out, err := capture(ctx, run, "sh", "-c", script, "sh", e2eProxyInstance, bin)
	if err != nil {
		t.Fatalf("write the remote proxy wrapper: %v", err)
	}
	dir := strings.TrimSpace(out)
	t.Cleanup(func() { _, rmErr := capture(context.WithoutCancel(ctx), run, "rm", "-rf", dir); logCleanup(rmErr) })
	return dir + "/herrscher"
}

func holdForward(ctx context.Context, t *testing.T, run runner.SSH, remote string) {
	t.Helper()
	held := run.Command(ctx, "", "sleep", "60")
	held.Args = slices.Insert(held.Args, 1, "-v")
	stderr, err := held.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := held.Start(); err != nil {
		t.Fatalf("hold the forward for %s open: %v", remote, err)
	}
	confirmed := make(chan struct{}, 1)
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		lines := bufio.NewScanner(stderr)
		for lines.Scan() {
			if forwardConfirmed(lines.Text(), remote) {
				select {
				case confirmed <- struct{}{}:
				default:
				}
			}
		}
	}()
	guard := time.AfterFunc(forwardConfirmTimeout, func() { logCleanup(held.Process.Kill()) })
	t.Cleanup(func() {
		guard.Stop()
		logCleanup(held.Process.Kill())
		<-drained
		logCleanup(held.Wait())
	})
	select {
	case <-confirmed:
	case <-drained:
		t.Fatalf("the far end never confirmed the forward %s", remote)
	}
}

func forwardConfirmed(line, remote string) bool {
	const prefix = "remote forward success for: listen "
	at := strings.Index(line, prefix+remote)
	if at < 0 {
		return false
	}
	next := line[at+len(prefix)+len(remote):]
	return strings.HasPrefix(next, ":") || strings.HasPrefix(next, ",")
}

func remoteWorkspace(ctx context.Context, t *testing.T, target string) string {
	t.Helper()
	run := runner.SSH{Target: target}
	out, err := capture(ctx, run, "sh", "-c", "d=$(mktemp -d)/ws; mkdir -p $d; echo $d")
	if err != nil {
		t.Fatalf("make a remote workspace: %v", err)
	}
	ws := strings.TrimSpace(out)
	t.Cleanup(func() { _, rmErr := capture(context.WithoutCancel(ctx), run, "rm", "-rf", ws); logCleanup(rmErr) })
	return ws
}

func mustGit(t *testing.T, dir string, argv ...string) {
	t.Helper()
	cmd := gitenv.Command(t.Context(), argv...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(argv, " "), err, out)
	}
}

func runnerForTest(t *testing.T, h state.Host) hostRunner {
	t.Helper()
	run, err := runnerFor(newHostMessages(), testLanguage(), io.Discard, noMultiplexingLayout(), h)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

const remoteRuntimeDirRule = `uid=$(id -u); p=/run/user/$uid; if [ -d "$p" ] && [ ! -L "$p" ] && [ "$(stat -c '%a %u' "$p")" = "700 $uid" ]; then echo "$p/herrscher"; else echo "/tmp/herrscher-$uid"; fi`

func expectedRemoteRuntimeDir(ctx context.Context, t *testing.T, target string) string {
	t.Helper()
	out, err := capture(ctx, runner.SSH{Target: target}, "sh", "-c", remoteRuntimeDirRule)
	if err != nil {
		t.Fatalf("work out the expected remote runtime dir: %v", err)
	}
	return strings.TrimSpace(out)
}

func removeRemoteSocketOnExit(t *testing.T, target, path string) {
	t.Helper()
	t.Cleanup(func() {
		_, err := capture(context.Background(), runner.SSH{Target: target}, remoteSocketRemovalArgv(path)...)
		logCleanup(err)
	})
}

func TestE2EEphemeralRunnerLeavesNoSocketBehind(t *testing.T) {
	target := e2eTarget(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	layout := testRuntime(t)

	const instID = "e2eend"
	bare := runner.SSH{Target: target}
	dir := remoteSocketDir(ctx, t, target)
	orphan := control.RemoteCommandSocketPath(dir, instID, e2eSessionName)
	other := control.RemoteCommandSocketPath(dir, instID, "e2e-other")
	work := remoteScratchDir(ctx, t, target)
	bin := work + "/herrscher"
	marker := work + "/run-ended"
	installRemoteScript(ctx, t, bare, bin, orphanBridgeScript(marker))
	digest, err := bare.BinaryDigest(ctx, bin)
	if err != nil {
		t.Fatalf("digest the installed binary: %v", err)
	}
	if _, err := capture(ctx, bare, "sh", "-c", `: > "$1"`, "sh", other); err != nil {
		t.Fatalf("plant the other session's socket: %v", err)
	}
	removeRemoteFileOnExit(t, target, other)
	removeRemoteFileOnExit(t, target, orphan)

	sup := e2eSupervisor(ctx, t, layout, instID, state.Host{Name: e2eHostName, SSH: target, Bin: bin, BinSHA256: digest})
	sup.Start(e2eSession(work, "true"))
	t.Cleanup(func() { logCleanup(sup.Stop(e2eSessionName)) })
	awaitRemote(t, "the run to end", func() bool { return remotePathPresent(ctx, t, bare, marker) })
	awaitRemote(t, "the supervisor's post-run cleanup to remove the orphan socket", func() bool {
		return !remotePathPresent(ctx, t, bare, orphan)
	})
	if !remotePathPresent(ctx, t, bare, other) {
		t.Fatal("the post-run cleanup removed another session's socket on the same host")
	}
}
