package main

import (
	"context"
	"errors"
	"testing"
)

func TestRunServeRejectsUnknownFlag(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := runServe(context.Background(), testRuntime(t), testMessages(), []string{"-no-such-flag"}, serveDaemon); err == nil {
		t.Fatal("an unknown flag must be an error, returned to main to exit 1")
	}
}

func TestServeRefusesARemoteCategoryOtherThanTheMemory(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	t.Setenv("HERRSCHER_REMOTE", "backend")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := runServe(ctx, testRuntime(t), testMessages(), nil, serveDaemon); !errors.Is(err, errRemoteUnsupported) {
		t.Fatalf("serve with a remote backend = %v, want errRemoteUnsupported", err)
	}
}
