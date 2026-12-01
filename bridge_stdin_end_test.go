package main

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestRemoteBridgeEndsWithItsStdinAndItsChildren(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	if _, err := io.WriteString(writer, "HS_TEST_STDIN_END=1\n\n"); err != nil {
		t.Fatal(err)
	}
	stdin := bufio.NewReader(reader)
	if err := applyEnvFromStdin(testMessages(), stdin); err != nil {
		t.Fatal(err)
	}
	ctx := endWhenStdinCloses(context.Background(), stdin)

	child := exec.CommandContext(ctx, "sleep", "300")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill() })
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	waited := make(chan error, 1)
	go func() { waited <- child.Wait() }()
	select {
	case <-waited:
	case <-time.After(10 * time.Second):
		t.Fatal("the child of the remote bridge outlived the closed stdin")
	}
}

func TestBridgeKeepsRunningWhileItsStdinIsOpen(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	defer func() { _ = writer.Close() }()
	stdin := bufio.NewReader(reader)
	ctx := endWhenStdinCloses(context.Background(), stdin)
	select {
	case <-ctx.Done():
		t.Fatal("the bridge ended while its stdin was still open")
	case <-time.After(200 * time.Millisecond):
	}
}
