package host

import (
	"context"
	"os"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/memory/recallfile"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/memorylink"
)

func TestASessionIsRefusedTheRecallSettingsAndTheOperatorSetsThem(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "lead"}}, nil)
	h := authzHubOver(t, st, reg)
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead"))
	kind, typed := hubRefusal(ctx, h, []string{"memory", "recall", "--items=3"})
	if !typed || kind != authz.RefusalNeverForSession {
		t.Fatalf("a session setting the recall = refusal %v (typed %t), want never-for-session", kind, typed)
	}

	settings := recallfile.SettingsBeside(st.Path()).Path()
	if _, err := os.Stat(settings); !os.IsNotExist(err) {
		t.Fatalf("a refused session left a settings file behind: %v", err)
	}

	memoryReg := cli.NewRegistry(clitext.NewMessages())
	if err := mountMemoryFamily(memoryReg, clitext.NewMessages(), fixedLanguage(i18n.English), st, memorylink.NewLocal(clitext.NewMessages())); err != nil {
		t.Fatal(err)
	}
	set, err := dispatchText(WithLocalOperator(context.Background()), memoryReg, []string{"memory", "recall", "--items=3", "--budget-tokens=400", "--json"})
	if err != nil {
		t.Fatalf("the operator was refused the recall settings: %v", err)
	}
	const want = `{"items":3,"budgettokens":400}`
	if set != want {
		t.Fatalf("recall = %s\nwant %s", set, want)
	}
	if _, err := os.Stat(settings); err != nil {
		t.Fatalf("the operator's write left no settings file: %v", err)
	}
}
