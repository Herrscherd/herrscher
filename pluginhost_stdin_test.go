package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/host"
)

func runPluginHostChild() int {
	contracts.Default = hostedMemoryRegistry()
	if err := runPluginHost(context.Background(), testMessages(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func TestAPluginHostTiedToItsInputStopsWhenItsDaemonIsGone(t *testing.T) {
	child, announced := pluginHostChild(t, "--"+host.PluginHostStopWithStdinFlag)
	daemonEnd, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	exited := startPluginHostChild(t, child)
	waitForAnnouncement(t, announced, exited)

	if err := daemonEnd.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-exited:
		if err != nil {
			t.Fatalf("plugin-host = %v, want a clean stop", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the plugin-host outlived the daemon that held its input")
	}
}

func TestAPluginHostStartedByHandRunsWithoutAnInput(t *testing.T) {
	child, announced := pluginHostChild(t)
	exited := startPluginHostChild(t, child)
	waitForAnnouncement(t, announced, exited)
	waitForAnnouncement(t, announced, exited)
}

func pluginHostChild(t *testing.T, flags ...string) (*exec.Cmd, <-chan transport.Announcement) {
	t.Helper()
	key, err := announceKeyFromSecret(longAnnounceKey, testMessages())
	if err != nil {
		t.Fatal(err)
	}
	broker := startBroker(t)
	announced := watchAnnouncements(t, broker, key)
	child := exec.CommandContext(t.Context(), os.Args[0], append([]string{"--instance", "memory-0"}, flags...)...)
	child.Stdout, child.Stderr = io.Discard, os.Stderr
	child.Env = append(
		os.Environ(),
		reexecMarker+"="+reexecPluginHost,
		"HERRSCHER_NATS="+broker,
		"HERRSCHER_ANNOUNCE_KEY="+longAnnounceKey,
		"HERRSCHER_BIND=",
	)
	return child, announced
}

func startPluginHostChild(t *testing.T, child *exec.Cmd) <-chan error {
	t.Helper()
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- child.Wait() }()
	return exited
}

func waitForAnnouncement(t *testing.T, announced <-chan transport.Announcement, exited <-chan error) {
	t.Helper()
	select {
	case <-announced:
	case err := <-exited:
		t.Fatalf("the plugin-host stopped instead of announcing itself: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the plugin-host announced nothing")
	}
}
