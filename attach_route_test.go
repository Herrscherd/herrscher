package main

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

func TestAttachIsTheSessionTail(t *testing.T) {
	err := runCommand(context.Background(), host.RuntimeLayout{}, clitext.NewMessages(), host.NewMessages(), attachVerbName, []string{"--bogus"})
	if !errors.Is(err, errUnknownArgument) {
		t.Fatalf("attach --bogus = %v, want the session tail to refuse the unknown argument", err)
	}
}
