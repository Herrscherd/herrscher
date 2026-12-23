package host

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func listMemoryAs(t *testing.T, st *state.State, principal authz.Principal, args map[string]string) memoryListReply {
	t.Helper()
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, principal)
	res, err := listRunnerOf(st)(ctx, contracts.Input{Args: args, JSON: true})
	if err != nil {
		t.Fatalf("memory list as %+v: %v", principal, err)
	}
	raw, ok := renderedOK(res, true)
	if !ok {
		t.Fatalf("memory list returned %T, want the JSON text", res.Data())
	}
	var reply memoryListReply
	if err := json.Unmarshal([]byte(raw), &reply); err != nil {
		t.Fatalf("memory list JSON: %v in %s", err, raw)
	}
	return reply
}

func idsOf(rows []memoryRow) string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return strings.Join(ids, ",")
}

func TestAReadMemberSessionListsItsGovernedMemory(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]contracts.Node{
		"projects/shop/decisions/api": {Key: "projects/shop/decisions/api", Kind: contracts.KindDecision, Title: "API versioning"},
	}})
	st := governedMemoryState(t)
	reply := listMemoryAs(t, st, authz.Principal{ID: "chat:2", Session: "lead"}, nil)
	if idsOf(reply.Memories) != "projects/shop/decisions/api" {
		t.Fatalf("a read member's session listed %+v, want the governed project node", reply.Memories)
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
	_, err := listRunnerOf(st)(ctx, contracts.Input{JSON: true})
	if err == nil {
		t.Fatal("a session of a person outside the governed project listed its memory")
	}
}

func TestAnUnlinkedDeviceCannotListMemory(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	st := governedMemoryState(t)
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, authz.Principal{ID: "device:x"})
	_, err := listRunnerOf(st)(ctx, contracts.Input{JSON: true})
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
	reply := listMemoryAs(t, st, authz.Principal{ID: "chat:1"}, nil)
	var got []string
	for _, row := range reply.Memories {
		got = append(got, row.ID+"="+row.Scope)
	}
	want := "agents/bob/notes/tone=agent,projects/shop/api=project"
	if strings.Join(got, ",") != want {
		t.Fatalf("memory list = %v, want %s", got, want)
	}
	if reply.Total != 2 || reply.Truncated {
		t.Fatalf("total = %d, truncated = %t, want 2 and false", reply.Total, reply.Truncated)
	}
}

func TestMemoryListFindsTheProjectMemoryBehindOutOfScopeNodes(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]contracts.Node{
		"orgs/acme":         {Key: "orgs/acme", Kind: contracts.KindOrganization, Title: "acme"},
		"projects/shop/api": {Key: "projects/shop/api", Kind: contracts.KindProject, Title: "api"},
	}})
	st := governedMemoryState(t)
	reply := listMemoryAs(t, st, authz.Principal{ID: "chat:1"}, map[string]string{"limit": "1"})
	if idsOf(reply.Memories) != "projects/shop/api" || reply.Total != 1 || reply.Truncated {
		t.Fatalf("memory list --limit 1 = %+v, want the project memory, total 1, not truncated", reply)
	}
}

func TestMemoryListSaysWhenTheLimitCutsTheListInIDOrder(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]contracts.Node{
		"projects/shop/c": {Key: "projects/shop/c", Kind: contracts.KindProject, Title: "c"},
		"projects/shop/a": {Key: "projects/shop/a", Kind: contracts.KindProject, Title: "a"},
		"projects/shop/b": {Key: "projects/shop/b", Kind: contracts.KindProject, Title: "b"},
	}})
	st := governedMemoryState(t)
	reply := listMemoryAs(t, st, authz.Principal{ID: "chat:1"}, map[string]string{"limit": "2"})
	if idsOf(reply.Memories) != "projects/shop/a,projects/shop/b" {
		t.Fatalf("memories = %s, want the first two by id", idsOf(reply.Memories))
	}
	if reply.Total != 3 || !reply.Truncated {
		t.Fatalf("total = %d, truncated = %t, want 3 and true", reply.Total, reply.Truncated)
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
	reply := listMemoryAs(t, st, authz.Principal{ID: "chat:1"}, nil)
	if len(reply.Memories) != 1 {
		t.Fatalf("memory list returned %d rows, want 1", len(reply.Memories))
	}
	title := reply.Memories[0].Title
	if runes := []rune(title); len(runes) != memoryExcerptRunes || !strings.HasPrefix(title, "premier second mot") {
		t.Fatalf("title = %q, want the first %d runes of the normalized body", title, memoryExcerptRunes)
	}
	if reply.Memories[0].Date != "2026-12-20" {
		t.Fatalf("date = %q, want the last seen date", reply.Memories[0].Date)
	}
}

func TestMemoryListCarriesTheRecallsAndTheLastRecallDateOfEachMemory(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]contracts.Node{
		"projects/shop/api":  {Key: "projects/shop/api", Kind: contracts.KindProject, Title: "api"},
		"projects/shop/docs": {Key: "projects/shop/docs", Kind: contracts.KindProject, Title: "docs"},
	}})
	st := governedMemoryState(t)
	raw := `{"counted":true,"memories":{"projects/shop/api":{"recalls":3,"last":"2026-12-21T08:00:00Z"}},"turns":[]}`
	if err := os.WriteFile(memoryRecallsPath(statePathOf(st)), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	reply := listMemoryAs(t, st, authz.Principal{ID: "chat:1"}, nil)
	byID := make(map[string]memoryRow, len(reply.Memories))
	for _, row := range reply.Memories {
		byID[row.ID] = row
	}
	if api := byID["projects/shop/api"]; api.Recalls == nil || *api.Recalls != 3 || api.LastRecalledAt != "2026-12-21T08:00:00Z" {
		t.Fatalf("recalled memory = %+v, want 3 recalls and the last recall date", api)
	}
	if docs := byID["projects/shop/docs"]; docs.Recalls == nil || *docs.Recalls != 0 || docs.LastRecalledAt != "" {
		t.Fatalf("never recalled memory = %+v, want 0 recalls and no date", docs)
	}
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, authz.Principal{ID: "chat:1"})
	res, err := listRunnerOf(st)(ctx, contracts.Input{Args: nil, JSON: true})
	if err != nil {
		t.Fatal(err)
	}
	encoded, ok := renderedOK(res, true)
	if !ok || strings.Count(encoded, `"lastRecalledAt"`) != 1 || !strings.Contains(encoded, `"recalls":0`) {
		t.Fatalf("memory list JSON = %s, want the date only on the recalled memory and recalls 0 on the other", encoded)
	}
}

func TestMemoryListTitleDoesNotCutARune(t *testing.T) {
	title := memoryTitleOf(contracts.Node{Body: strings.Repeat("é", memoryExcerptRunes+10)})
	if title != strings.Repeat("é", memoryExcerptRunes) {
		t.Fatalf("title = %q, want %d whole runes", title, memoryExcerptRunes)
	}
}

func TestMemoryListAsksOnlyForMemoryKindsAndNoLimitOfItsOwn(t *testing.T) {
	fake := useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	st := governedMemoryState(t)
	listMemoryAs(t, st, authz.Principal{ID: "chat:1"}, map[string]string{"limit": "2"})
	if fake.lastQuery.Limit != 0 {
		t.Fatalf("query limit = %d, want 0: the host truncates after filtering", fake.lastQuery.Limit)
	}
	if len(fake.lastQuery.Kinds) != len(memoryKinds()) {
		t.Fatalf("query kinds = %v, want the memory kinds", fake.lastQuery.Kinds)
	}
}

func listRunnerOf(st *state.State) cli.Runner {
	return memoryListRun(newHostMessages(), clitext.NewMessages(), func() i18n.Language { return i18n.English }, st)
}

func TestMemoryListOmitsRecallsWhenTheOrchestratorDoesNotCount(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]contracts.Node{
		"projects/shop/api": {Key: "projects/shop/api", Kind: contracts.KindProject, Title: "api"},
	}})
	st := governedMemoryState(t)
	raw := `{"memories":{"projects/shop/api":{"recalls":3,"last":"2026-12-21T08:00:00Z"}},"turns":[]}`
	if err := os.WriteFile(memoryRecallsPath(statePathOf(st)), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, authz.Principal{ID: "chat:1"})
	res, err := listRunnerOf(st)(ctx, contracts.Input{JSON: true})
	if err != nil {
		t.Fatal(err)
	}
	encoded, ok := renderedOK(res, true)
	if !ok || strings.Contains(encoded, `"recalls"`) || strings.Contains(encoded, `"lastRecalledAt"`) {
		t.Fatalf("list without orchestrator counts = %s, want no recall counts", encoded)
	}
}

func TestMemoryListAnswersWithUnknownCountsWhenTheLedgerIsUnreadable(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]contracts.Node{
		"projects/shop/api": {Key: "projects/shop/api", Kind: contracts.KindProject, Title: "api"},
	}})
	st := governedMemoryState(t)
	path := memoryRecallsPath(statePathOf(st))
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	reply := listMemoryAs(t, st, authz.Principal{ID: "chat:1"}, nil)
	if len(reply.Memories) != 1 || reply.Memories[0].Recalls != nil {
		t.Fatalf("list with an unreadable ledger = %+v, want the memory with unknown counts", reply.Memories)
	}
	if !strings.Contains(reply.RecallsWarning, filepath.Clean(path)) {
		t.Fatalf("recalls warning = %q, want the ledger path %q", reply.RecallsWarning, path)
	}
}
