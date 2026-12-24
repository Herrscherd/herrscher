package host

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const sshdReadyWait = 5 * time.Second

type testSSHD struct {
	dir  string
	home string
	port int
	cmd  *exec.Cmd
}

func requireSSHTools(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"ssh", "ssh-keygen", "ssh-agent", "ssh-add"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is needed for the ssh host key tests", tool)
		}
	}
	if _, err := sshdPath(); err != nil {
		t.Skip("sshd is needed for the ssh host key tests")
	}
	if _, err := sftpServerPath(); err != nil {
		t.Skip("sftp-server is needed for the ssh host key tests")
	}
}

func sftpServerPath() (string, error) {
	for _, path := range []string{"/usr/lib/ssh/sftp-server", "/usr/lib/openssh/sftp-server", "/usr/libexec/sftp-server", "/usr/libexec/openssh/sftp-server"} {
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return exec.LookPath("sftp-server")
}

func sshdPath() (string, error) {
	if path, err := exec.LookPath("sshd"); err == nil {
		return path, nil
	}
	for _, dir := range []string{"/usr/sbin", "/usr/local/sbin"} {
		if _, err := os.Stat(filepath.Join(dir, "sshd")); err == nil {
			return filepath.Join(dir, "sshd"), nil
		}
	}
	return "", exec.ErrNotFound
}

func keygen(t *testing.T, path string) {
	t.Helper()
	keygenWith(t, path, "-t", "ed25519")
}

func keygenWith(t *testing.T, path string, args ...string) {
	t.Helper()
	argv := append([]string{"-q"}, args...)
	argv = append(argv, "-N", "", "-f", path)
	if out, err := exec.CommandContext(t.Context(), "ssh-keygen", argv...).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen %s: %v: %s", path, err, out)
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listener address %v is not a tcp address", listener.Addr())
	}
	closeListener(t, listener)
	return addr.Port
}

func closeListener(t *testing.T, listener net.Listener) {
	t.Helper()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
}

func startDaemon(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	tieToOwner(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stopProcess(t, cmd) })
}

func stopProcess(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if cmd.ProcessState != nil {
		return
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Error(err)
	}
	var exited *exec.ExitError
	if err := cmd.Wait(); err != nil && !errors.As(err, &exited) {
		t.Error(err)
	}
}

func startTestSSHD(t *testing.T) *testSSHD {
	t.Helper()
	return startTestSSHDWithHostKey(t, "-t", "ed25519")
}

func startTestSSHDWithHostKey(t *testing.T, keyArgs ...string) *testSSHD {
	t.Helper()
	requireSSHTools(t)
	dir := t.TempDir()
	keygenWith(t, filepath.Join(dir, "hostkey"), keyArgs...)
	keygen(t, filepath.Join(dir, "client"))
	authorized, err := os.ReadFile(filepath.Join(dir, "client.pub"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "authorized_keys"), authorized, 0o600); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(dir, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	server := &testSSHD{dir: dir, home: home, port: freePort(t)}
	server.writeConfig(t)
	server.start(t)
	agentSock := testSocketPath(t, "agent.sock")
	startDaemon(t, exec.CommandContext(t.Context(), "ssh-agent", "-D", "-a", agentSock))
	waitForAgentSocket(t, agentSock)
	t.Setenv("SSH_AUTH_SOCK", agentSock)
	if out, err := exec.CommandContext(t.Context(), "ssh-add", filepath.Join(dir, "client")).CombinedOutput(); err != nil {
		t.Fatalf("ssh-add: %v: %s", err, out)
	}
	return server
}

func waitForAgentSocket(t *testing.T, path string) {
	t.Helper()
	if !holdsWithin(t, pollEvery(t, 20*time.Millisecond), sshdReadyWait, func() bool {
		_, err := os.Stat(path)
		return err == nil
	}) {
		t.Fatalf("ssh-agent did not create %s", path)
	}
}

func (s *testSSHD) writeConfig(t *testing.T) {
	t.Helper()
	sftp, err := sftpServerPath()
	if err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(s.dir, "isolated-session")
	script := fmt.Sprintf("#!/bin/sh\nHOME=%s\nexport HOME\ncd \"$HOME\" || exit 1\ncase \"$SSH_ORIGINAL_COMMAND\" in\n  \"\"|sftp|internal-sftp|%s) exec %s ;;\nesac\nexec /bin/sh -c \"$SSH_ORIGINAL_COMMAND\"\n", s.home, sftp, sftp)
	if err := os.WriteFile(wrapper, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf(`Port %d
ListenAddress 127.0.0.1
HostKey %s
AuthorizedKeysFile %s
PubkeyAuthentication yes
PasswordAuthentication no
KbdInteractiveAuthentication no
UsePAM no
StrictModes no
ForceCommand %s
Subsystem sftp internal-sftp
`, s.port, filepath.Join(s.dir, "hostkey"), filepath.Join(s.dir, "authorized_keys"), wrapper)
	if err := os.WriteFile(filepath.Join(s.dir, "sshd_config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (s *testSSHD) start(t *testing.T) {
	t.Helper()
	sshd, err := sshdPath()
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	cmd := exec.CommandContext(t.Context(), sshd, "-D", "-e", "-f", filepath.Join(s.dir, "sshd_config"))
	cmd.Stderr = &logs
	startDaemon(t, cmd)
	s.cmd = cmd
	var dialer net.Dialer
	listening := holdsWithin(t, pollEvery(t, 20*time.Millisecond), sshdReadyWait, func() bool {
		conn, err := dialer.DialContext(t.Context(), "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(s.port)))
		if err != nil {
			return false
		}
		if closeErr := conn.Close(); closeErr != nil {
			t.Log(closeErr)
		}
		return true
	})
	if !listening {
		t.Fatalf("sshd did not listen on %d: %s", s.port, logs.String())
	}
}

func (s *testSSHD) restartWithNewHostKey(t *testing.T) {
	t.Helper()
	stopProcess(t, s.cmd)
	for _, name := range []string{"hostkey", "hostkey.pub"} {
		if err := os.Remove(filepath.Join(s.dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
	}
	keygen(t, filepath.Join(s.dir, "hostkey"))
	s.start(t)
}

func (s *testSSHD) target(t *testing.T) string {
	t.Helper()
	current, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("ssh://%s@127.0.0.1:%d", current.Username, s.port)
}

func (s *testSSHD) fingerprintOnDisk(t *testing.T) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-lf", filepath.Join(s.dir, "hostkey.pub")).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(out))[1]
}

func (s *testSSHD) publicKeyBody(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(s.dir, "hostkey.pub"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(raw))[1]
}

func pinFor(t *testing.T, target string) (runner.HostKey, string) {
	t.Helper()
	key, err := runner.ScanHostKey(t.Context(), target, nil)
	if err != nil {
		t.Fatal(err)
	}
	pinned := filepath.Join(t.TempDir(), "pinned.known_hosts")
	if err := runner.PinHostKey(pinned, key); err != nil {
		t.Fatal(err)
	}
	return key, pinned
}

func TestE2EScannedHostKeyMatchesSshKeygenAndPinsTheConnection(t *testing.T) {
	server := startTestSSHD(t)
	target := server.target(t)
	key, pinned := pinFor(t, target)
	if key.Fingerprint != server.fingerprintOnDisk(t) {
		t.Fatalf("the scanned fingerprint %s must be the one ssh-keygen reads, %s", key.Fingerprint, server.fingerprintOnDisk(t))
	}
	transport := runner.SSH{Target: target, KnownHosts: pinned}
	out, err := transport.Command(t.Context(), "", "echo", "pinned-ok").Output()
	if err != nil || strings.TrimSpace(string(out)) != "pinned-ok" {
		t.Fatalf("a pinned host must answer through its known_hosts, got %q (%v)", out, err)
	}
}

func TestE2EScanLearnsTheKeyWithoutLoggingIn(t *testing.T) {
	server := startTestSSHD(t)
	target := server.target(t)
	key, err := runner.ScanHostKey(t.Context(), target, nil)
	if err != nil {
		t.Fatalf("a scan must learn the key even though it never logs in, got %v", err)
	}
	if key.Fingerprint != server.fingerprintOnDisk(t) {
		t.Fatalf("the scan must read the key the server presents, got %s", key.Fingerprint)
	}
}

func TestE2EChangedHostKeyBlocksThePinnedHost(t *testing.T) {
	server := startTestSSHD(t)
	target := server.target(t)
	confirmed, pinned := pinFor(t, target)
	server.restartWithNewHostKey(t)
	transport := runner.SSH{Target: target, KnownHosts: pinned}
	var stderr bytes.Buffer
	cmd := transport.Command(t.Context(), "", "echo", "must-not-run")
	cmd.Stderr = &stderr
	if err := cmd.Run(); err == nil {
		t.Fatal("a changed host key must refuse the connection, not repair itself")
	}
	seen, err := runner.ScanHostKey(t.Context(), target, nil)
	if err != nil {
		t.Fatal(err)
	}
	if seen.Fingerprint == confirmed.Fingerprint {
		t.Fatal("the restarted host must present a new key for the test to mean anything")
	}
	host := fleet.Host{AllProjects: true, Name: "build1", SSH: target, Workspace: "/srv/work", Bin: "/srv/bin/herrscher", HostKey: confirmed.Fingerprint, KnownHosts: pinned}
	run, err := runnerFor(clitext.NewMessages(), testLanguage(), io.Discard, noMultiplexingLayout(), runner.NewSSHVersion(), host)
	if err != nil {
		t.Fatal(err)
	}
	probe := probeHost(t.Context(), clitext.NewMessages(), testLanguage()(), runner.NewSSHVersion(), host, run, true, 0)
	checked := host
	if err := probe.apply(&checked); err != nil {
		t.Fatal(err)
	}
	if checked.KeyChanged != seen.Fingerprint {
		t.Fatalf("host check must record the key it saw, got %q", checked.KeyChanged)
	}
	if !strings.Contains(strings.Join(probe.notes, "\n"), seen.Fingerprint) {
		t.Fatalf("host check must say which key replaced the pinned one, notes %q", probe.notes)
	}
	p := placerWithLayout(t, checked, "", noMultiplexingLayout())
	if _, err := p.Ready(t.Context(), "build1"); !errors.Is(err, errHostKeyChanged) {
		t.Fatalf("a blocked host must take no new session, got %v", err)
	}
}

func TestE2EChangedBinaryRefusesANewSession(t *testing.T) {
	server := startTestSSHD(t)
	target := server.target(t)
	_, pinned := pinFor(t, target)
	layout := noMultiplexingLayout()
	bin := filepath.Join(t.TempDir(), "herrscher")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	digest, err := runner.FileSHA256(bin)
	if err != nil {
		t.Fatal(err)
	}
	host := fleet.Host{AllProjects: true, Name: "build1", SSH: target, Workspace: "/srv/work", Bin: bin, HostKey: server.fingerprintOnDisk(t), KnownHosts: pinned, BinSHA256: digest}
	p := productionPlacerWithLayout(t, host, layout)
	slot, err := p.Ready(t.Context(), "build1")
	if err != nil {
		t.Fatalf("the recorded binary must be admitted, got %v", err)
	}
	slot.Release()
	if err = os.WriteFile(bin, []byte("#!/bin/sh\necho tampered\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = p.Ready(t.Context(), "build1")
	if !errors.Is(err, runner.ErrBinaryChanged) {
		t.Fatalf("a binary that no longer matches its digest must refuse the launch, got %v", err)
	}
	if errors.Is(err, errHostUnreachable) {
		t.Fatalf("a changed binary is not an unreachable host, it must not be waited for: %v", err)
	}
}

func TestStartDaemonStopsAndReapsTheProcessWhenItsTestEnds(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sleep is not available on windows")
	}
	var daemon *exec.Cmd
	t.Run("daemon", func(t *testing.T) {
		daemon = exec.CommandContext(t.Context(), "sleep", "60")
		startDaemon(t, daemon)
	})
	if daemon.ProcessState == nil {
		t.Fatal("a daemon must be killed and reaped when the test that started it ends")
	}
}

func TestStopProcessIsSafeToCallTwice(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sleep is not available on windows")
	}
	cmd := exec.CommandContext(t.Context(), "sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stopProcess(t, cmd)
	stopProcess(t, cmd)
}

func TestE2EHostAddProvisionsOverAnSSHURITarget(t *testing.T) {
	current, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	realBin := filepath.Join(current.HomeDir, ".herrscher", "bin", "herrscher")
	_, realBefore := os.Stat(realBin)
	server := startTestSSHD(t)
	target, hostKey := matchingTarget(t, server)
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetSource(sourceRoot(t)); err != nil {
		t.Fatal(err)
	}
	if _, err := addHost(t.Context(), clitext.NewMessages(), testLanguage(), io.Discard, testRuntime(t), runner.NewSSHVersion(), st, addArgs(target, hostKey)); err != nil {
		t.Fatalf("a host that presents the given key must provision: %v", err)
	}
	added, ok := st.FindHost("build1")
	if !ok || added.Bin == "" || added.BinSHA256 == "" {
		t.Fatalf("the added host is not provisioned: %+v", added)
	}
	if !strings.HasPrefix(added.Bin, server.home+string(filepath.Separator)) {
		t.Fatalf("the binary must be installed under the isolated HOME %s, got %s", server.home, added.Bin)
	}
	if _, after := os.Stat(realBin); (after == nil) != (realBefore == nil) {
		t.Fatalf("the provisioning test must not change the real home, %s", realBin)
	}
}
