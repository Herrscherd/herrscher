package host

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/memory/recallfile"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func runMemoryAs(t *testing.T, st *state.State, principal authz.Principal, argv ...string) (string, error) {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountMemoryFamily(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, localMemory{messages: clitext.NewMessages()}); err != nil {
		t.Fatal(err)
	}
	return dispatchText(authz.WithPrincipal(context.Background(), principal), reg, append([]string{"memory"}, argv...))
}

func TestAReadMemberSessionListsItsGovernedMemoryAndItsRecalls(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]contracts.Node{
		"projects/shop/decisions/api": {Key: "projects/shop/decisions/api", Kind: contracts.KindDecision, Title: "API versioning"},
	}})
	st := governedMemoryState(t)
	raw := `{"counted":true,"memories":{"projects/shop/decisions/api":{"recalls":3,"last":"2026-12-21T08:00:00Z"}}}`
	if err := os.WriteFile(recallfile.Beside(st.Path()).Path(), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	listed, err := runMemoryAs(t, st, authz.Principal{ID: "chat:2", Session: "lead"}, "list")
	if err != nil {
		t.Fatalf("a read member's session was refused the list: %v", err)
	}
	const want = `{"memories":[{"id":"projects/shop/decisions/api","scope":"project","title":"API versioning","recalls":3,"lastRecalledAt":"2026-12-21T08:00:00Z"}],"total":1,"truncated":false}`
	if listed != want {
		t.Fatalf("list = %s\nwant %s", listed, want)
	}
}

func TestASessionOutsideTheProjectIsRefusedTheList(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	st := governedMemoryState(t)
	if err := st.AddPerson(organisation.Person{ID: "max", Identities: []string{"chat:3"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "stray", Project: "shop", Repo: "api", Person: "max"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := runMemoryAs(t, st, authz.Principal{ID: "chat:3", Session: "stray"}, "list"); !errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("list from a session outside the governed project: err = %v, want errProjectRoleTooLow", err)
	}
}

func TestAnUnlinkedDeviceCannotListMemory(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	if _, err := runMemoryAs(t, governedMemoryState(t), authz.Principal{ID: "device:x"}, "list"); !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("an unlinked device listed memory: err = %v, want authz.ErrCallerUnlinked", err)
	}
}

func TestSettleRecallsCountsTheTurnAndHandsItOnWithoutKeys(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	driver := testDriver(driverNeeds{recalls: openMemoryRecalls(statePath, slog.New(slog.DiscardHandler))})
	count := 1
	settled := driver.settleRecalls(contracts.Event{T: eventwire.EventReply, Done: true, SessionIncarnation: "inc", TurnID: "t1", Injected: []contracts.InjectedPart{
		{Part: contracts.ContextMemory, Keys: []string{"agents/a"}, Items: &count},
	}})
	if settled.Injected[0].Keys != nil {
		t.Fatalf("settled part %+v still carries keys for the gateways and transcript", settled.Injected[0])
	}
	if err := driver.recalls.Flush(t.Context()); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	counts, err := recallfile.Beside(statePath).Read()
	if err != nil {
		t.Fatal(err)
	}
	if tally, known := counts.Of("agents/a"); !known || tally.Recalls != 1 {
		t.Fatalf("tally = %+v, known = %t, want 1 recall", tally, known)
	}
}
