package daemonproxy

import (
	"context"
	"io"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/termpaint"
	"github.com/Herrscherd/herrscher/internal/boundedbuf"
)

const (
	closeGrace  = 200 * time.Millisecond
	waitDelay   = time.Second
	loginBin    = "herrscher"
	stderrLimit = 64 << 10
)

// Conn is a daemon socket reached through `ssh <target> <bin> proxy <channel>`:
// Write reaches the daemon through the remote proxy and Read returns what it answers.
type Conn struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	stderr *boundedbuf.Tail
	cancel context.CancelFunc
	killed *atomic.Bool
}

// Dial starts the ssh process that carries channel from the daemon of target.
// bin is the herrscher binary on target, the one host add recorded; an empty bin
// falls back to herrscher on the login PATH. The caller closes the returned connection
// with Close, which is what ends the ssh process when the daemon keeps the channel open.
func Dial(ctx context.Context, target, bin string, channel Channel) (*Conn, error) {
	if bin == "" {
		bin = loginBin
	}
	procCtx, cancel := context.WithCancel(ctx)
	cmd := runner.SSH{Target: target}.Command(procCtx, "", bin, Verb, channel.String())
	killed := &atomic.Bool{}
	cmd.Cancel = func() error {
		killed.Store(true)
		return cmd.Process.Kill()
	}
	cmd.WaitDelay = waitDelay
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stderr := boundedbuf.NewTail(stderrLimit)
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	return &Conn{cmd: cmd, stdin: stdin, stdout: stdout, stderr: stderr, cancel: cancel, killed: killed}, nil
}

// Read returns what the daemon answered through the proxy.
func (c *Conn) Read(p []byte) (int, error) {
	return c.stdout.Read(p)
}

// Write sends bytes to the daemon through the proxy.
func (c *Conn) Write(p []byte) (int, error) {
	return c.stdin.Write(p)
}

// CloseWrite ends the request side, which the remote proxy relays as end of input.
func (c *Conn) CloseWrite() error {
	return c.stdin.Close()
}

// Stderr is the tail of the remote proxy's standard error, at most stderrLimit bytes with control bytes written as Go escapes like \x1b, readable while ssh runs.
func (c *Conn) Stderr() string {
	return tailWithin(termpaint.EscapeLines(c.stderr.String()).String(), stderrLimit)
}

func tailWithin(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	tail := text[len(text)-limit:]
	if newline := strings.IndexByte(tail, '\n'); newline >= 0 && newline < len(tail)-1 {
		return tail[newline+1:]
	}
	for start := range len(tail) {
		if utf8.RuneStart(tail[start]) {
			return tail[start:]
		}
	}
	return ""
}

// Close waits briefly for the ssh process to exit on its own, reporting its status,
// then stops it. A stopped process is how a channel ends when the daemon keeps it open,
// so that kill is not reported as an error.
func (c *Conn) Close() error {
	obs.LogCleanup(c.stdin.Close())
	exited := make(chan error, 1)
	go func() {
		exited <- c.cmd.Wait()
	}()
	grace := time.NewTimer(closeGrace)
	defer grace.Stop()
	var err error
	select {
	case err = <-exited:
	case <-grace.C:
		c.cancel()
		err = <-exited
	}
	c.cancel()
	if err != nil && !c.killed.Load() {
		return err
	}
	return nil
}
