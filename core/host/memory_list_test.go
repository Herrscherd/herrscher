package host

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func listMemoryAs(t *testing.T, st *state.State, principal authz.Principal, args map[string]string) []memoryRow {
	t.Helper()
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, principal)
	res, err := memoryListRun(newHostMessages(), st)(ctx, contracts.Input{Args: args, JSON: true})
	if err != nil {
		t.Fatalf("memory list as %+v: %v", principal, err)
	}
	raw, ok := res.Data().(string)
	if !ok {
		t.Fatalf("memory list returned %T, want the JSON text", res.Data())
	}
	var rows []memoryRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("memory list JSON: %v in %s", err, raw)
	}
	return rows
}

func TestAReadMemberSessionListsItsGovernedMemory(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]contracts.Node{
		"projects/shop/decisions/api": {Key: "projects/shop/decisions/api", Kind: contracts.KindDecision, Title: "API versioning"},
	}})
	st := governedMemoryState(t)
	rows := listMemoryAs(t, st, authz.Principal{ID: "chat:2", Session: "lead"}, nil)
	if len(rows) != 1 || rows[0].ID != "projects/shop/decisions/api" {
		t.Fatalf("a read member's session listed %+v, want the governed project node", rows)
	}
}

func TestASessionOutsideTheProjectIsRefusedTheList(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	st := governedMemoryState(t)
	if err := st.AddPerson(state.Person{ID: "max", Identities: []string{"chat:3"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "stray", Project: "shop", Repo: "api", Person: "max"}, nil); err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, authz.Principal{ID: "chat:3", Session: "stray"})
	_, err := memoryListRun(newHostMessages(), st)(ctx, contracts.Input{JSON: true})
	if err == nil {
		t.Fatal("a session of a person outside the governed project listed its memory")
	}
}

func TestAnUnlinkedDeviceCannotListMemory(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	st := governedMemoryState(t)
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, authz.Principal{ID: "device:x"})
	_, err := memoryListRun(newHostMessages(), st)(ctx, contracts.Input{JSON: true})
	if !errors.Is(err, state.ErrCallerUnlinked) {
		t.Fatalf("an unlinked device listed memory: err = %v, want state.ErrCallerUnlinked", err)
	}
}

func TestMemoryListKeepsAgentAndProjectMemoriesOfMemoryKinds(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]contracts.Node{
		"agents/bob/notes/tone":   {Key: "agents/bob/notes/tone", Kind: contracts.KindDecision, Title: "tone"},
		"agents/bob/skills/greet": {Key: "agents/bob/skills/greet", Kind: contracts.KindSkill, Title: "greet"},
		"orgs/acme":               {Key: "orgs/acme", Kind: contracts.KindOrganization, Title: "acme"},
		"projects/shop/api":       {Key: "projects/shop/api", Kind: contracts.KindProject, Title: "api"},
		"projects/shop/raw":       {Key: "projects/shop/raw", Kind: contracts.KindTranscript, Title: "raw"},
	}})
	st := governedMemoryState(t)
	rows := listMemoryAs(t, st, authz.Principal{ID: "chat:1"}, nil)
	var got []string
	for _, row := range rows {
		got = append(got, row.ID+"="+row.Scope)
	}
	want := "agents/bob/notes/tone=agent,projects/shop/api=project"
	if strings.Join(got, ",") != want {
		t.Fatalf("memory list = %v, want %s", got, want)
	}
}

func TestMemoryListTitleFallsBackToAnExcerptAndCarriesTheLastSeenDate(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]contracts.Node{
		"projects/shop/untitled": {
			Key:  "projects/shop/untitled",
			Kind: contracts.KindProject,
			Body: "  premier\n\tsecond   " + strings.Repeat("mot ", 60),
			Meta: map[string]string{contracts.MetaLastSeen: "2026-12-20"},
		},
	}})
	st := governedMemoryState(t)
	rows := listMemoryAs(t, st, authz.Principal{ID: "chat:1"}, nil)
	if len(rows) != 1 {
		t.Fatalf("memory list returned %d rows, want 1", len(rows))
	}
	if runes := []rune(rows[0].Title); len(runes) != memoryExcerptRunes || !strings.HasPrefix(rows[0].Title, "premier second mot") {
		t.Fatalf("title = %q, want the first %d runes of the normalized body", rows[0].Title, memoryExcerptRunes)
	}
	if rows[0].Date != "2026-12-20" {
		t.Fatalf("date = %q, want the last seen date", rows[0].Date)
	}
}

func TestMemoryListHonoursTheLimitAndAsksOnlyForMemoryKinds(t *testing.T) {
	fake := useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	st := governedMemoryState(t)
	listMemoryAs(t, st, authz.Principal{ID: "chat:1"}, map[string]string{"limit": "2"})
	if fake.lastQuery.Limit != 2 {
		t.Fatalf("query limit = %d, want 2", fake.lastQuery.Limit)
	}
	if len(fake.lastQuery.Kinds) != len(memoryKinds()) {
		t.Fatalf("query kinds = %v, want the memory kinds", fake.lastQuery.Kinds)
	}
}
