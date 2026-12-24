package main

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type stoppedVerb struct {
	err error
}

func (v stoppedVerb) Dispatch(context.Context, []string) (contracts.Result, error) {
	return contracts.Result{}, v.err
}

func (v stoppedVerb) WantsJSON([]string) bool { return false }

func TestDispatchPrintsTheReportOfAStoppedCommandBeforeItsRefusal(t *testing.T) {
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdout
	os.Stdout = write
	t.Cleanup(func() { os.Stdout = previous })

	refused := dispatchAndPrint(t.Context(), clitext.NewMessages(), stoppedVerb{err: cli.Stopped(errors.New("boom"), contracts.DataResult("- validation: done"))}, []string{"host", "add"}, i18n.English)
	os.Stdout = previous
	if closeErr := write.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	printed, err := io.ReadAll(read)
	if err != nil {
		t.Fatal(err)
	}
	if refused == nil {
		t.Fatal("a stopped command must still fail")
	}
	if !strings.Contains(string(printed), "- validation: done") {
		t.Fatalf("the step report must reach stdout, got %q", printed)
	}
}
