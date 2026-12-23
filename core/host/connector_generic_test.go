//go:build !windows

package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/language"
)

type memoryNotes struct {
	mu    sync.Mutex
	texts map[string]string
}

func notesConnector(store *memoryNotes) *contracts.Connector {
	target := contracts.OperationParam{Name: "book", Help: "notes.param.book", Role: contracts.ParamTarget, Required: true}
	key := contracts.OperationParam{Name: "key", Help: "notes.param.key", Role: contracts.ParamScopedPath, Required: true}
	text := contracts.OperationParam{Name: "text", Help: "notes.param.text", Role: contracts.ParamValue, Required: true}
	return contracts.NewConnector(
		"notes",
		[]contracts.ConnectorKind{{Name: "memory", Help: "notes.kind.memory"}},
		func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) (*memoryNotes, error) {
			return store, nil
		},
		contracts.NewOperation(contracts.OperationSpec{Resource: contracts.ResourceFolder, Name: "get", Help: "notes.op.get", Effect: contracts.EffectRead, Params: []contracts.OperationParam{target, key}},
			func(_ context.Context, notes *memoryNotes, call contracts.OperationCall) (contracts.OperationOutput, error) {
				notes.mu.Lock()
				defer notes.mu.Unlock()
				saved, found := notes.texts[call.Path("key").String()]
				if !found {
					return contracts.OperationOutput{}, contracts.ErrConnectorNotFound
				}
				return contracts.OperationOutput{Data: saved}, nil
			}),
		contracts.NewOperation(contracts.OperationSpec{Resource: contracts.ResourceFolder, Name: "put", Help: "notes.op.put", Effect: contracts.EffectWrite, Params: []contracts.OperationParam{target, key, text}},
			func(_ context.Context, notes *memoryNotes, call contracts.OperationCall) (contracts.OperationOutput, error) {
				saved, _ := call.Value("text")
				notes.mu.Lock()
				defer notes.mu.Unlock()
				notes.texts[call.Path("key").String()] = saved
				return contracts.OperationOutput{}, nil
			}),
		contracts.NewOperation(contracts.OperationSpec{Resource: contracts.ResourceFolder, Name: "purge", Help: "notes.op.purge", Effect: contracts.EffectAdmin, Params: []contracts.OperationParam{target, key}},
			func(_ context.Context, notes *memoryNotes, call contracts.OperationCall) (contracts.OperationOutput, error) {
				notes.mu.Lock()
				defer notes.mu.Unlock()
				delete(notes.texts, call.Path("key").String())
				return contracts.OperationOutput{}, nil
			}),
	)
}

func newNotesRig(t *testing.T, access connectors.Access) (connRig, *memoryNotes) {
	t.Helper()
	store := &memoryNotes{texts: map[string]string{"ideas/today": "write the port"}}
	return newConnectorRig(t, notesConnector(store), connectors.Instance{Name: "mine", Kind: "memory", Default: access}), store
}

func TestASecondConnectorGetsItsVerbsAndToolsWithNoHostChange(t *testing.T) {
	rig, _ := newNotesRig(t, connectors.AccessRead)
	specs, err := rig.hub.reg.Specs(i18n.English)
	if err != nil && !errors.Is(err, clitext.ErrUndeclaredKey) {
		t.Fatal(err)
	}
	tools := make(map[string]bool)
	for _, spec := range specs {
		if spec.Path[0] == "notes" {
			tools[strings.Join(spec.Path, " ")] = spec.Tool
		}
	}
	want := map[string]bool{"notes get": true, "notes list": true, "notes log": true, "notes put": false, "notes purge": false, "notes add": false, "notes grant": false, "notes remove": false, "notes usage": false, "notes prune": false}
	for verb, tool := range want {
		if got, declared := tools[verb]; !declared || got != tool {
			t.Errorf("%s: declared %v, self tool %v, want declared with self tool %v", verb, declared, got, tool)
		}
	}
	out, err := rig.dispatch(t, "notes", "get", "mine", "ideas/today")
	if err != nil || out != `"write the port"` {
		t.Fatalf("notes get = %q, %v, want the note as its JSON data", out, err)
	}
	if pending := pendingApprovals(rig.approvals, nil); len(pending) != 0 {
		t.Fatalf("a read asked the operator: %+v", pending)
	}
}

func TestASecondConnectorsWriteIsAskedUnderItsCanonicalSubjectAndJournaled(t *testing.T) {
	rig, store := newNotesRig(t, connectors.AccessWrite)
	done := rig.dispatchAsync(t, []string{"notes", "put", "--key", "ideas/tomorrow", "--book", "mine", "--text", "ship it"})
	pending := onlyPending(t, rig.approvals)
	if pending.Tool != approval.VerbTool || pending.Subject != `notes put mine ideas/tomorrow --text "ship it"` {
		t.Fatalf("pending = %+v, want the write asked under its canonical subject", pending)
	}
	answerApproval(rig.approvals, pending.ID, approval.Allow)
	if err := <-done; err != nil {
		t.Fatalf("the approved write failed: %v", err)
	}
	store.mu.Lock()
	saved := store.texts["ideas/tomorrow"]
	store.mu.Unlock()
	if saved != "ship it" {
		t.Fatalf("the note holds %q, want the approved write", saved)
	}
	entries := rig.journal(t)
	if len(entries) != 1 || entries[0].Op != "put" || entries[0].Instance != "mine" || entries[0].Path != "ideas/tomorrow" || entries[0].Outcome != connectors.OutcomeDone || entries[0].Incarnation == "" {
		t.Fatalf("journal = %+v, want the write under the session's incarnation", entries)
	}
	raw, err := json.Marshal(entries)
	if err != nil || strings.Contains(string(raw), "ship it") {
		t.Fatalf("the journal holds the value of the write: %s, %v", raw, err)
	}
}

func TestASecondConnectorsAccessAndAdminAreTheHosts(t *testing.T) {
	t.Setenv(language.EnvVar, "en")
	rig, store := newNotesRig(t, connectors.AccessRead)
	rig.refusedWithoutAQuestion(t, "notes", "put", "mine", "ideas/today", "--text", "overwritten")
	if _, err := rig.store.SetRole("session:s1", "steward", ""); err != nil {
		t.Fatal(err)
	}
	rig.refusedWithoutAQuestion(t, "notes", "purge", "mine", "ideas/today")
	rig.refusedWithoutAQuestion(t, "notes", "grant", "mine", "--agent", "agent-a", "--access", "write")
	store.mu.Lock()
	saved := store.texts["ideas/today"]
	store.mu.Unlock()
	if saved != "write the port" {
		t.Fatalf("the note changed to %q", saved)
	}
	out, err := rig.dispatch(t, "notes", "log")
	if err != nil || !journalsRefusedWrite(t, out) {
		t.Fatalf("notes log = %q, %v, want the refused write journaled", out, err)
	}
}

func journalsRefusedWrite(t *testing.T, log string) bool {
	t.Helper()
	refused, err := clitext.NewMessages().Text(i18n.English, clitext.HostConnectorOutcomeRefused, nil)
	if err != nil {
		t.Fatalf("outcome text in English: %v", err)
	}
	return strings.Contains(log, "put mine:ideas/today  "+refused)
}

func TestAnAdminVerbIsRefusedToASessionWithoutAQuestionAndChangesNothing(t *testing.T) {
	rig, store := newNotesRig(t, connectors.AccessWrite)
	if _, err := rig.dispatch(t, "notes", "purge", "--key", "ideas/today", "--book", "mine"); err == nil || !strings.Contains(err.Error(), "only the operator") {
		t.Fatalf("an admin verb from a session: err = %v, want the operator-only refusal", err)
	}
	if pending := pendingApprovals(rig.approvals, nil); len(pending) != 0 {
		t.Fatalf("the operator was asked about an admin verb the session may not run: %+v", pending)
	}
	store.mu.Lock()
	saved := store.texts["ideas/today"]
	store.mu.Unlock()
	if saved != "write the port" {
		t.Fatalf("the note holds %q after a refused purge", saved)
	}
}

func TestDescribeListsConnectorVerbsAsTheHandWrittenDecisions(t *testing.T) {
	verbs := []authz.Verb{
		{Path: []string{"notes", "read"}, Rule: authz.Rule{Mounted: true, Role: contracts.RoleViewer, Sessions: contracts.SessionReads, Stewards: contracts.SessionAll, Level: contracts.LevelRead}, Access: &contracts.Access{Level: contracts.LevelRead}},
		{Path: []string{"notes", "write"}, Rule: authz.Rule{Mounted: true, Role: contracts.RoleOperator, Sessions: contracts.SessionAll, Stewards: contracts.SessionAll, Level: contracts.LevelWrite}, Access: &contracts.Access{Level: contracts.LevelWrite}},
		{Path: []string{"notes", "send"}, Rule: authz.Rule{Mounted: true, Role: contracts.RoleOperator, Sessions: contracts.SessionAll, Stewards: contracts.SessionAll, Level: contracts.LevelSend}, Access: &contracts.Access{Level: contracts.LevelSend}},
		{Path: []string{"notes", "change"}, Rule: authz.Rule{Mounted: true, Role: contracts.RoleOperator, Sessions: contracts.SessionAsks, Stewards: contracts.SessionAsks, Level: contracts.LevelWrite}, Access: &contracts.Access{Level: contracts.LevelWrite}},
		{Path: []string{"notes", "grant"}, Rule: authz.Rule{Mounted: true, Role: contracts.RoleOperator, Sessions: contracts.SessionNever, Stewards: contracts.SessionNever, Level: contracts.LevelAdmin}, Access: &contracts.Access{Level: contracts.LevelAdmin}},
		{Path: []string{"session", "list"}, Access: &contracts.Access{Level: contracts.LevelAdmin}},
	}
	everything := []string{"notes change", "notes grant", "notes read", "notes send", "notes write", "session list"}
	readOnly := []string{"notes read"}
	agentReach := []string{"notes read", "notes send", "notes write"}
	cases := []struct {
		holder authz.Holder
		allow  []string
	}{
		{authz.Human(authz.RoleOwner), everything},
		{authz.Human(authz.RoleOperator), everything},
		{authz.Human(authz.RoleMember), readOnly},
		{authz.Human(authz.RoleViewer), readOnly},
		{authz.Agent(), agentReach},
		{authz.Steward(), []string{"notes read", "notes send", "notes write", "session list"}},
		{authz.Human(authz.RoleNone), nil},
	}
	for _, tc := range cases {
		scope := authz.Describe(tc.holder, verbs)
		if !slices.Equal(scope.Allow, tc.allow) {
			t.Errorf("%s runs %v, want %v", tc.holder, scope.Allow, tc.allow)
		}
	}
}

func TestRoleShowOnTheLocalPathClassesHostedReadAndWriteVerbs(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	statePath := filepath.Join(dir, "state.json")
	notes := notesConnector(&memoryNotes{texts: make(map[string]string)})
	if err := connectors.Open(dir, notes.Family()).Add(ctx, connectors.Instance{Name: "mine", Kind: "memory", Default: connectors.AccessRead}, nil, ""); err != nil {
		t.Fatal(err)
	}
	st := state.NewState(statePath)
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	options := Options{Runtime: testRuntime(t), StatePath: statePath, DefaultCmd: "banyan", Connectors: []*contracts.Connector{notes}}
	reg, _, err := buildTestRegistry(ctx, options, st, sup, nil, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = reg.Dispatch(ctx, []string{"role", "grant", "--principal", "chat:1", "--role", "member"}); err != nil {
		t.Fatal(err)
	}
	out, err := cli.Plain(reg.Dispatch(ctx, []string{"role", "show", "--principal", "chat:1"}))
	if err != nil {
		t.Fatal(err)
	}
	runs := out[:strings.LastIndex(out, "\n")]
	if !strings.Contains(runs, "notes get") {
		t.Fatalf("role show lists %q as not run by a member, want the hosted read verb among the runs:\n%s", "notes get", out)
	}
	never := out[strings.LastIndex(out, "\n")+1:]
	if !strings.Contains(never, "notes put") {
		t.Fatalf("role show lists %q as run or silent for a member, want the hosted write verb among the never runs:\n%s", "notes put", out)
	}
}
