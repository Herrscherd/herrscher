//go:build !windows

package host

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

const (
	remoteEventTimeout = 30 * time.Second
	e2eHostName        = "e2e"
	e2eSessionName     = "e2e-session"
	e2eFirstTurn       = "start"
)

func e2eSupervisor(ctx context.Context, t *testing.T, layout RuntimeLayout, instID string, host fleet.Host) *supervisor.Supervisor {
	t.Helper()
	t.Cleanup(func() { exitControlMaster(context.WithoutCancel(ctx), t, layout, host.SSH) })
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", layout, nil)
	sup.SetInstanceID(instID)
	sup.SetCommandSocket(func(session string) string { return layout.Socket("herrscher-e2e-" + session + ".sock") })
	sup.SetHostLookup(func(name string) (supervisor.Placement, bool) {
		if name != e2eHostName {
			return supervisor.Placement{}, false
		}
		return supervisor.Placement{SSH: host.SSH, Bin: host.Bin, BinSHA256: host.BinSHA256, HostKey: host.HostKey, KnownHosts: host.KnownHosts}, true
	})
	return sup
}

func e2eSession(dir, cmd string) state.Session {
	return state.Session{Person: authz.LocalPersonID, Name: e2eSessionName, ChannelID: "e2e", Cmd: cmd, Host: e2eHostName, Dir: dir}
}

func provisionedE2EHost(ctx context.Context, t *testing.T, target string) fleet.Host {
	t.Helper()
	h := e2eHost(ctx, t, target, remoteWorkspace(ctx, t, target))
	provisioned, err := provisionHost(ctx, clitext.NewMessages(), fixedLanguageSource(i18n.English), runnerForTest(t, h), h, sourceRoot(t))
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	return provisioned
}

func remoteScratchDir(ctx context.Context, t *testing.T, target string) string {
	t.Helper()
	bare := runner.SSH{Target: target}
	out, err := capture(ctx, bare, "mktemp", "-d")
	if err != nil {
		t.Fatalf("scratch dir: %v", err)
	}
	dir := strings.TrimSpace(out)
	t.Cleanup(func() {
		_, err := capture(context.WithoutCancel(ctx), bare, "rm", "-rf", "--", dir)
		obs.LogCleanup(err)
	})
	return dir
}

func installRemoteScript(ctx context.Context, t *testing.T, run runner.SSH, path, body string) {
	t.Helper()
	if _, err := capture(ctx, run, "sh", "-c", `printf '%s' "$1" > "$2" && chmod 700 "$2"`, "sh", body, path); err != nil {
		t.Fatalf("install %s: %v", path, err)
	}
}

func removeRemoteFileOnExit(t *testing.T, target, path string) {
	t.Helper()
	t.Cleanup(func() {
		_, err := capture(context.Background(), runner.SSH{Target: target}, "rm", "-f", "--", path)
		obs.LogCleanup(err)
	})
}

func remotePathPresent(ctx context.Context, t *testing.T, run runner.SSH, path string) bool {
	t.Helper()
	out, err := capture(ctx, run, "sh", "-c", `if [ -e "$1" ]; then echo present; else echo absent; fi`, "sh", path)
	if err != nil {
		t.Fatalf("probe %s: %v", path, err)
	}
	return strings.TrimSpace(out) == "present"
}

func remoteProcessAlive(ctx context.Context, t *testing.T, run runner.SSH, pid string) bool {
	t.Helper()
	out, err := capture(ctx, run, "sh", "-c", `if kill -0 "$1" 2>/dev/null; then echo alive; else echo gone; fi`, "sh", pid)
	if err != nil {
		t.Fatalf("probe process %s: %v", pid, err)
	}
	return strings.TrimSpace(out) == "alive"
}

func awaitRemote(t *testing.T, what string, done func() bool) {
	t.Helper()
	if !holdsWithin(t, pollEvery(t, 200*time.Millisecond), remoteEventTimeout, done) {
		t.Fatalf("%s did not happen within %s", what, remoteEventTimeout)
	}
}

func orphanBridgeScript(marker string) string {
	return `#!/bin/sh
command_socket=""
while IFS= read -r line; do
  [ -z "$line" ] && break
  case "$line" in
    HERRSCHER_COMMAND_SOCKET=*) command_socket=${line#HERRSCHER_COMMAND_SOCKET=} ;;
  esac
done
prev=""
for arg in "$@"; do
  if [ "$prev" = "--hub-socket" ]; then rm -f -- "$arg"; : > "$arg"; fi
  prev=$arg
done
rm -f -- "$command_socket"
: > "$command_socket"
: > "` + marker + `"
`
}

func holdingBackendScript(pidFile string) string {
	return "#!/bin/sh\necho $$ > \"" + pidFile + "\"\nexec sleep 300\n"
}

func holdLocalHub(ctx context.Context, t *testing.T, layout RuntimeLayout, instID string) {
	t.Helper()
	listener, err := control.Listen(ctx, control.SocketPath(layout, instID, e2eSessionName))
	if err != nil {
		t.Fatalf("listen the local hub socket: %v", err)
	}
	acceptor := control.Serve(ctx, listener)
	go func() {
		for conn := range acceptor.Conns() {
			obs.LogCleanup(conn.Write(contracts.Event{T: eventwire.EventInput, Text: e2eFirstTurn}))
			go func() {
				<-ctx.Done()
				obs.CloseRead(conn)
			}()
		}
	}()
}

func localSSHClients(t *testing.T, target string) []int {
	t.Helper()
	entries, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		if parentPID(pid) == os.Getpid() && isSSHTo(pid, target) {
			pids = append(pids, pid)
		}
	}
	return pids
}

func parentPID(pid int) int {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return -1
	}
	text := string(raw)
	fields := strings.Fields(text[strings.LastIndex(text, ")")+1:])
	if len(fields) < 2 {
		return -1
	}
	ppid, err := strconv.Atoi(fields[1])
	if err != nil {
		return -1
	}
	return ppid
}

func isSSHTo(pid int, target string) bool {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		return false
	}
	args := strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
	return filepath.Base(args[0]) == "ssh" && slices.Contains(args, target)
}

func TestE2EStoppingTheLocalSSHEndsTheRemoteBridge(t *testing.T) {
	target := e2eTarget(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	layout := testRuntime(t)

	const instID = "e2estop"
	bare := runner.SSH{Target: target}
	host := provisionedE2EHost(ctx, t, target)
	work := remoteScratchDir(ctx, t, target)
	pidFile := work + "/backend.pid"
	backend := work + "/backend"
	installRemoteScript(ctx, t, bare, backend, holdingBackendScript(pidFile))
	holdLocalHub(ctx, t, layout, instID)
	sup := e2eSupervisor(ctx, t, layout, instID, host)
	sess := e2eSession(work, backend)
	sess.Vendor = e2eBackend(t)
	sup.Start(sess)
	t.Cleanup(func() { obs.LogCleanup(sup.Stop(e2eSessionName)) })

	var pid string
	awaitRemote(t, "the remote backend to start", func() bool {
		out, err := capture(ctx, bare, "cat", "--", pidFile)
		pid = strings.TrimSpace(out)
		return err == nil && pid != ""
	})
	clients := localSSHClients(t, target)
	if len(clients) == 0 {
		t.Fatal("no local ssh client carries the bridge")
	}
	for _, client := range clients {
		if err := syscall.Kill(client, syscall.SIGKILL); err != nil {
			t.Fatalf("kill local ssh %d: %v", client, err)
		}
	}
	awaitRemote(t, "the remote backend to end once its local ssh is gone", func() bool {
		return !remoteProcessAlive(ctx, t, bare, pid)
	})
	awaitRemote(t, "the session to start its remote backend again", func() bool {
		out, err := capture(ctx, bare, "cat", "--", pidFile)
		next := strings.TrimSpace(out)
		return err == nil && next != "" && next != pid && remoteProcessAlive(ctx, t, bare, next)
	})
}

func exitControlMaster(ctx context.Context, t *testing.T, layout RuntimeLayout, target string) {
	t.Helper()
	path, err := runner.ControlPathFor(layout, target)
	if err != nil {
		t.Log(err)
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "ssh", "-O", "exit", "-o", "ControlPath="+path, "--", target).CombinedOutput(); err != nil {
		t.Logf("ssh -O exit: %v: %s", err, out)
	}
}
