package supervisor

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func readEnvBlock(t *testing.T, reader *bufio.Reader) string {
	t.Helper()
	var block strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("stdin ended before the blank line that closes the environment block: %v", err)
		}
		block.WriteString(line)
		if line == "\n" {
			return block.String()
		}
	}
}

func TestRemoteBridgeStdinStaysOpenUntilTheRunEnds(t *testing.T) {
	s := remoteSupervisor(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd, err := s.bridgeCommand(ctx, state.Session{Name: "s1", ChannelID: "c1", Cmd: "banyan", Host: "build1", Dir: "/srv/work/s1"})
	if err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(cmd.Stdin)
	readEnvBlock(t, reader)

	ended := make(chan error, 1)
	go func() {
		_, err := reader.ReadByte()
		ended <- err
	}()
	select {
	case err := <-ended:
		t.Fatalf("stdin closed right after the environment block (%v): the remote bridge would stop at once", err)
	case <-time.After(200 * time.Millisecond):
	}

	cancel()
	select {
	case err := <-ended:
		if !errors.Is(err, io.EOF) {
			t.Fatalf("stdin ended with %v, want end of file", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stdin stayed open after the run ended: the remote bridge would outlive it")
	}
}
