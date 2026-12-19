package host

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestApproveAskRefusesWithoutADaemon(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountApproveFamily(reg, approveFamily{cliMessages: clitext.NewMessages(), lang: fixedLanguage(i18n.English)}); err != nil {
		t.Fatal(err)
	}
	noDaemon := func(context.Context, string, []string) (string, bool, error) { return "", false, nil }
	forwardDaemonOwnedCommands(reg, RuntimeLayout{}, "inst", noDaemon, false)

	_, err := reg.Dispatch(context.Background(), []string{nsApprove, "ask", "--session", "s1", "--tool", "Bash"})
	if !errors.Is(err, errDaemonRequired) {
		t.Fatalf("err = %v, want the daemon-required refusal", err)
	}
}
