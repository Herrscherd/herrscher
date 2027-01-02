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
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/memory/recallfile"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"github.com/Herrscherd/herrscher/core/memorylink"
)

func runMemoryAs(t *testing.T, st *state.State, principal authz.Principal, argv ...string) (string, error) {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountMemoryFamily(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, memorylink.NewLocal(clitext.NewMessages())); err != nil {
		t.Fatal(err)
	}
	return dispatchText(authz.WithPrincipal(context.Background(), principal), reg, append([]string{"memory"}, argv...))
}

func TestAReadMemberSessionListsItsGovernedMemoryAndItsRecalls(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]memory.Node{
		"projects/shop/decisions/api": {Key: "projects/shop/decisions/api", Kind: memory.KindDecision, Title: "API versioning"},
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
	const want = `{"memories":[{"id":"projects/shop/decisions/api","scope":"project","kind":"decision","title":"API versioning","recalls":3,"lastRecalledAt":"2026-12-21T08:00:00Z"}],"total":1,"truncated":false,"globals":0,"recalledToday":{"memories":0,"turns":0}}`
	if listed != want {
		t.Fatalf("list = %s\nwant %s", listed, want)
	}
}

func TestAReadMemberSessionReadsOneMemoryWhole(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]memory.Node{
		"projects/shop/decisions/api": {Key: "projects/shop/decisions/api", Kind: memory.KindDecision, Title: "API versioning", Body: "Use v2 everywhere\n\nsince 2027"},
	}})
	shown, err := runMemoryAs(t, governedMemoryState(t), authz.Principal{ID: "chat:2", Session: "lead"}, "show", "--key", "projects/shop/decisions/api")
	if err != nil {
		t.Fatalf("a read member's session was refused the memory: %v", err)
	}
	if shown != "Use v2 everywhere\n\nsince 2027" {
		t.Fatalf("show = %q, want the body of the memory", shown)
	}
}

func TestASessionOutsideTheProjectIsRefusedTheList(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]memory.Node)})
	st := governedMemoryState(t)
	if err := st.AddPerson(organisation.Person{ID: "max", Identities: []string{"chat:3"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "stray", Project: "shop", Repo: "api", Person: "max"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := runMemoryAs(t, st, authz.Principal{ID: "chat:3", Session: "stray"}, "list"); !errors.Is(err, projects.ErrSessionRole) {
		t.Fatalf("list from a session outside the governed project: err = %v, want projects.ErrSessionRole", err)
	}
}

func TestAnUnlinkedDeviceCannotListMemory(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]memory.Node)})
	if _, err := runMemoryAs(t, governedMemoryState(t), authz.Principal{ID: "device:x"}, "list"); !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("an unlinked device listed memory: err = %v, want authz.ErrCallerUnlinked", err)
	}
}

func TestATurnCountsTheMemoriesItRecalledAndHidesTheirKeys(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	recalls := openMemoryRecalls(statePath, slog.New(slog.DiscardHandler))
	agent := newStandInAgent()
	var replies []contracts.Event
	driver := testDriver(driverNeeds{name: "s", link: agent.link(), recalls: recalls, publish: func(event contracts.Event) {
		if event.Body.Type() == contracts.EventReply {
			replies = append(replies, event)
		}
	}})
	agent.answers(t, driver, inputFrame("hello"), contracts.Event{SessionIncarnation: "inc", TurnID: "t1", Body: contracts.ReplyEvent{Injected: []contracts.InjectedPart{
		{Part: contracts.ContextMemory, Keys: []string{"agents/a"}, Items: new(1)},
	}}})
	if len(replies) != 1 || len(eventview.Of(replies[0]).Injected) != 1 || eventview.Of(replies[0]).Injected[0].Keys != nil {
		t.Fatalf("published replies = %+v, want one whose memory part carries no key", replies)
	}
	if err := recalls.Flush(t.Context()); err != nil {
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
