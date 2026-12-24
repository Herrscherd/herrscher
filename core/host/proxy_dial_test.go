package host

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/internal/testsupport/vaultstate"
)

const (
	connectStandInEnv = "HERRSCHER_TEST_CONNECT_STAND_IN"
	proxyStandInEnv   = "HERRSCHER_TEST_SSH_STAND_IN"
	proxyStandInRoot  = "HERRSCHER_TEST_SSH_ROOT"
	proxyStandInBin   = "HERRSCHER_TEST_SSH_BIN"
	proxyTestTarget   = "build1"
	proxyTestBin      = "/home/build/.herrscher/bin/herrscher"
)

func TestMain(m *testing.M) {
	if os.Getenv(connectStandInEnv) != "" {
		if _, err := fmt.Fprint(os.Stdout, strings.Join(os.Args[1:], " ")); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	if os.Getenv(proxyStandInEnv) == "1" {
		os.Exit(runSSHStandIn())
	}
	backendfixture.Declare(&contracts.Default)
	if os.Getenv(hostFakeMCPEnv) != "" {
		os.Exit(gitenvtest.RunMain(m))
	}
	cleanup, err := vaultstate.Isolate()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := gitenvtest.RunMain(m)
	if cleanupErr := cleanup(); cleanupErr != nil {
		fmt.Fprintln(os.Stderr, cleanupErr)
		code = 1
	}
	os.Exit(code)
}

func runSSHStandIn() int {
	layout, err := runtimedir.At(os.Getenv(proxyStandInRoot))
	if err != nil {
		return 3
	}
	args := os.Args
	if len(args) < 3 || args[len(args)-3] != "--" || args[len(args)-2] != proxyTestTarget {
		return 6
	}
	remote := strings.Fields(args[len(args)-1])
	if len(remote) != 4 || remote[0] != "exec" || strings.Trim(remote[1], "'") != os.Getenv(proxyStandInBin) || strings.Trim(remote[2], "'") != "proxy" {
		return 4
	}
	channel, err := ParseProxyChannel(strings.Trim(remote[3], "'"))
	if err != nil {
		return 5
	}
	if err := RunProxy(context.Background(), clitext.NewMessages(), layout, "", proxyTestInstance, channel, os.Stdin, os.Stdout); err != nil {
		_, writeErr := os.Stderr.WriteString(err.Error() + "\n")
		obs.LogCleanup(writeErr)
		return 1
	}
	return 0
}

func installSSHStandIn(t *testing.T, layout runtimedir.Layout, bin string) {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = \"-V\" ]; then echo OpenSSH_10.6p2 >&2; exit 0; fi\nexec '" + binary + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(proxyStandInEnv, "1")
	t.Setenv(proxyStandInRoot, layout.Dir())
	t.Setenv(proxyStandInBin, bin)
}

func TestDialProxyCarriesACommandOverSSH(t *testing.T) {
	layout := testRuntime(t)
	installSSHStandIn(t, layout, proxyTestBin)
	serveProxyDaemon(t, CommandSocketPathIn(layout, proxyTestInstance), func(conn net.Conn) {
		line, err := bufio.NewReader(conn).ReadBytes('\n')
		if err != nil {
			return
		}
		_, writeErr := io.WriteString(conn, "echo "+strings.TrimSpace(string(line))+"\n")
		obs.LogCleanup(writeErr)
	})
	ctx, cancel := context.WithTimeout(context.Background(), proxyTestTimeout)
	defer cancel()
	conn, err := DialProxy(ctx, proxyTestTarget, proxyTestBin, ProxyCommand)
	if err != nil {
		t.Fatal(err)
	}
	if _, writeErr := io.WriteString(conn, `{"argv":["host","list"]}`+"\n"); writeErr != nil {
		t.Fatal(writeErr)
	}
	if closeErr := conn.CloseWrite(); closeErr != nil {
		t.Fatal(closeErr)
	}
	answer, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if answer != "echo {\"argv\":[\"host\",\"list\"]}\n" {
		t.Fatalf("answer = %q", answer)
	}
	if closeErr := conn.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
}

func TestDialProxyStreamsEventsAndCloseIsCleanWhenTheDaemonEnds(t *testing.T) {
	layout := testRuntime(t)
	installSSHStandIn(t, layout, proxyTestBin)
	serveProxyDaemon(t, EventsSocketPathIn(layout, proxyTestInstance), func(conn net.Conn) {
		reader := bufio.NewReader(conn)
		if _, err := reader.ReadBytes('\n'); err != nil {
			return
		}
		_, writeErr := io.WriteString(conn, `{"session":"a","seq":7}`+"\n")
		obs.LogCleanup(writeErr)
		_, drainErr := io.Copy(io.Discard, reader)
		obs.LogCleanup(drainErr)
	})
	ctx, cancel := context.WithTimeout(context.Background(), proxyTestTimeout)
	defer cancel()
	conn, err := DialProxy(ctx, proxyTestTarget, proxyTestBin, ProxyEvents)
	if err != nil {
		t.Fatal(err)
	}
	if _, writeErr := io.WriteString(conn, `{"session":"a"}`+"\n"); writeErr != nil {
		t.Fatal(writeErr)
	}
	event, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if event != `{"session":"a","seq":7}`+"\n" {
		t.Fatalf("event = %q", event)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("Close after a stopped stream = %v, want nil", err)
	}
}

func TestDialProxyCloseKillsAChannelTheDaemonKeepsOpen(t *testing.T) {
	layout := testRuntime(t)
	installSSHStandIn(t, layout, proxyTestBin)
	release := make(chan struct{})
	serveProxyDaemon(t, EventsSocketPathIn(layout, proxyTestInstance), func(conn net.Conn) {
		_, writeErr := io.WriteString(conn, `{"session":"a","seq":7}`+"\n")
		obs.LogCleanup(writeErr)
		<-release
	})
	t.Cleanup(func() { close(release) })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	conn, err := DialProxy(ctx, proxyTestTarget, proxyTestBin, ProxyEvents)
	if err != nil {
		t.Fatal(err)
	}
	event, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if event != `{"session":"a","seq":7}`+"\n" {
		t.Fatalf("event = %q", event)
	}
	closed := make(chan error, 1)
	go func() {
		closed <- conn.Close()
	}()
	select {
	case closeErr := <-closed:
		if closeErr != nil {
			t.Fatalf("Close on a channel the daemon keeps open = %v, want nil after the kill", closeErr)
		}
	case <-time.After(proxyTestTimeout):
		t.Fatal("Close did not stop the channel the daemon keeps open")
	}
}

func TestStderrIsEscapedBeforeItIsShown(t *testing.T) {
	conn := &ProxyConn{stderr: newBoundedBuffer(proxyStderrLimit)}
	if _, err := conn.stderr.Write([]byte("\x1b[31mred\x1b[0m\r\n\x1b]0;titre\x07ok\n\xff tail")); err != nil {
		t.Fatal(err)
	}
	const want = `\x1b[31mred\x1b[0m\r` + "\n" + `\x1b]0;titre\aok` + "\n" + `\xff tail`
	if got := conn.Stderr(); got != want {
		t.Fatalf("Stderr() = %q, want %q", got, want)
	}
}

func TestStderrStaysWithinItsLimitOnceEscaped(t *testing.T) {
	conn := &ProxyConn{stderr: newBoundedBuffer(proxyStderrLimit)}
	if _, err := conn.stderr.Write([]byte(strings.Repeat("\x1b", proxyStderrLimit/2) + "\nthe daemon reason é")); err != nil {
		t.Fatal(err)
	}
	got := conn.Stderr()
	if len(got) > proxyStderrLimit {
		t.Fatalf("Stderr() holds %d bytes once escaped, want at most %d", len(got), proxyStderrLimit)
	}
	if !strings.HasSuffix(got, "the daemon reason é") || !utf8.ValidString(got) {
		t.Fatalf("Stderr() = %q, want the valid tail ending with the reason", got[max(0, len(got)-64):])
	}
}

func TestStderrKeepsTheTailWhenTheLastLineIsLongOnceEscaped(t *testing.T) {
	conn := &ProxyConn{stderr: newBoundedBuffer(proxyStderrLimit)}
	if _, err := conn.stderr.Write([]byte("start\n" + strings.Repeat("\x1b", proxyStderrLimit/3) + "\n")); err != nil {
		t.Fatal(err)
	}

	got := conn.Stderr()

	if got == "" || len(got) > proxyStderrLimit || !strings.HasSuffix(got, `\x1b`+"\n") {
		t.Fatalf("Stderr() holds %d bytes, want the escaped tail of the last line within %d bytes", len(got), proxyStderrLimit)
	}
}

func TestStderrTailStartsOnAWholeLine(t *testing.T) {
	line := strings.Repeat("é", 1000) + "\n"
	text := strings.Repeat(line, proxyStderrLimit/len(line)+2)

	got := tailWithin(text, proxyStderrLimit)

	if len(got) > proxyStderrLimit || len(got)%len(line) != 0 || strings.Count(got, line) != len(got)/len(line) {
		t.Fatalf("tail of %d bytes starts with %q, want whole lines within %d bytes", len(got), got[:min(8, len(got))], proxyStderrLimit)
	}
}

func TestStderrTailWithoutALineBreakStartsOnARune(t *testing.T) {
	got := tailWithin(strings.Repeat("é", proxyStderrLimit)+"a", proxyStderrLimit)

	if len(got) > proxyStderrLimit || !utf8.ValidString(got) {
		t.Fatalf("tail of %d bytes is valid UTF-8 %v, want a whole-rune tail within %d bytes", len(got), utf8.ValidString(got), proxyStderrLimit)
	}
}

func TestBoundedBufferKeepsTheTailOfAStderrOverItsLimit(t *testing.T) {
	buf := newBoundedBuffer(proxyStderrLimit)
	if _, err := buf.Write([]byte("short\n")); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != "short\n" {
		t.Fatalf("stderr = %q, want the short output whole", got)
	}
	const reason = "the daemon reason\n"
	filler := strings.Repeat("x", 1023) + "\n"
	for range proxyStderrLimit/len(filler) + 1 {
		if _, err := buf.Write([]byte(filler)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := buf.Write([]byte(reason)); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if len(got) > proxyStderrLimit {
		t.Fatalf("stderr holds %d bytes, want at most the limit %d", len(got), proxyStderrLimit)
	}
	fillersThatFit := (proxyStderrLimit - len(reason)) / len(filler)
	if want := strings.Repeat(filler, fillersThatFit) + reason; got != want {
		t.Fatalf("stderr holds %d bytes, want the %d whole lines that fit before the reason, %d bytes", len(got), fillersThatFit, len(want))
	}
	if !buf.Dropped() {
		t.Fatal("stderr over its limit is not reported as dropped")
	}
}

func TestDialProxyReportsADaemonThatIsNotRunning(t *testing.T) {
	layout := testRuntime(t)
	installSSHStandIn(t, layout, proxyTestBin)
	ctx, cancel := context.WithTimeout(context.Background(), proxyTestTimeout)
	defer cancel()
	conn, err := DialProxy(ctx, proxyTestTarget, proxyTestBin, ProxyEvents)
	if err != nil {
		t.Fatal(err)
	}
	if _, readErr := io.ReadAll(conn); readErr != nil {
		t.Fatal(readErr)
	}
	closeErr := conn.Close()
	if closeErr == nil {
		t.Fatal("Close after a missing daemon = nil, want the remote exit status")
	}
	if !strings.Contains(conn.Stderr(), errProxyDaemonAbsent.Error()) {
		t.Fatalf("stderr = %q, want the daemon-absent reason", conn.Stderr())
	}
}

func TestDialProxyRefusesATargetSSHWouldReadAsAnOption(t *testing.T) {
	_, err := DialProxy(context.Background(), "-oProxyCommand=x", proxyTestBin, ProxyEvents)
	if !errors.Is(err, runner.ErrTargetDash) {
		t.Fatalf("DialProxy error = %v, want runner.ErrTargetDash", err)
	}
}

func TestDialProxyFallsBackToTheLoginPathWithoutARecordedBinary(t *testing.T) {
	layout := testRuntime(t)
	installSSHStandIn(t, layout, proxyLoginBin)
	ctx, cancel := context.WithTimeout(context.Background(), proxyTestTimeout)
	defer cancel()
	conn, err := DialProxy(ctx, proxyTestTarget, "", ProxyEvents)
	if err != nil {
		t.Fatal(err)
	}
	if _, readErr := io.ReadAll(conn); readErr != nil {
		t.Fatal(readErr)
	}
	if closeErr := conn.Close(); closeErr == nil {
		t.Fatal("Close after a missing daemon = nil, want the remote exit status")
	}
	if !strings.Contains(conn.Stderr(), errProxyDaemonAbsent.Error()) {
		t.Fatalf("stderr = %q, want the daemon-absent reason from the login-path herrscher", conn.Stderr())
	}
}

func TestDialProxyStderrCanBeReadWhileTheProcessRuns(t *testing.T) {
	layout := testRuntime(t)
	installSSHStandIn(t, layout, proxyTestBin)
	ctx, cancel := context.WithTimeout(context.Background(), proxyTestTimeout)
	defer cancel()
	conn, err := DialProxy(ctx, proxyTestTarget, proxyTestBin, ProxyEvents)
	if err != nil {
		t.Fatal(err)
	}
	if !holdsWithin(t, pollEvery(t, time.Millisecond), proxyTestTimeout, func() bool {
		return strings.Contains(conn.Stderr(), errProxyDaemonAbsent.Error())
	}) {
		t.Fatalf("stderr never showed the daemon-absent reason, got %q", conn.Stderr())
	}
	obs.LogCleanup(conn.Close())
}
