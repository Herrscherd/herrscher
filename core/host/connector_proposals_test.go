//go:build !windows

package host

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const deskFamily = "desk"

var proposalIDPattern = regexp.MustCompile(`[A-Z2-7]{26}`)

type memoryRemote struct {
	mu      sync.Mutex
	put     []string
	authors []string
	invites int
	seen    []contracts.Occupation
	capped  bool
}

func (r *memoryRemote) snapshot() ([]string, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.put), r.invites
}

func (r *memoryRemote) signedBy() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.authors)
}

func (r *memoryRemote) occupations() ([]contracts.Occupation, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.seen), r.capped
}

func (r *memoryRemote) recordEvents(call contracts.OperationCall) (contracts.OperationOutput, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = slices.Clone(call.Occupations)
	r.capped = call.OccupationsCapped
	return contracts.OperationOutput{}, nil
}

func deskOperations(remote *memoryRemote) *contracts.Connector {
	account := contracts.OperationParam{Name: "account", Help: "desk.param.account", Role: contracts.ParamTarget, Required: true}
	agendaPath := contracts.OperationParam{Name: "agenda", Help: "desk.param.agenda", Role: contracts.ParamScopedPath, Required: true}
	author := contracts.OperationParam{Name: "author", Help: "desk.param.author", Role: contracts.ParamValue, OperatorOnly: true}
	field := func(name string) contracts.OperationParam {
		return contracts.OperationParam{Name: name, Help: "desk.param." + name, Role: contracts.ParamValue}
	}
	return contracts.NewConnector(
		deskFamily,
		[]contracts.ConnectorKind{{Name: "memory", Help: "desk.kind.memory"}},
		func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) (*memoryRemote, error) {
			return remote, nil
		},
		contracts.NewOperation(contracts.OperationSpec{
			Resource: contracts.ResourceConnection, Name: "events", Help: "desk.op.events", Effect: contracts.EffectRead,
			Params:      []contracts.OperationParam{account, field("from"), field("to"), field("zone")},
			Occupations: &contracts.OccupationWindow{From: "from", To: "to"},
		}, func(_ context.Context, r *memoryRemote, call contracts.OperationCall) (contracts.OperationOutput, error) {
			return r.recordEvents(call)
		}),
		contracts.NewOperation(contracts.OperationSpec{
			Resource: contracts.ResourceConnection, Name: "put", Help: "desk.op.put", Effect: contracts.EffectWrite, Proposable: true,
			Params:      []contracts.OperationParam{account, agendaPath, field("title"), field("from"), field("to"), field("zone"), author},
			Occupations: &contracts.OccupationWindow{From: "from", To: "to"},
		}, func(_ context.Context, r *memoryRemote, call contracts.OperationCall) (contracts.OperationOutput, error) {
			if deskSlotTaken(call) {
				return contracts.OperationOutput{}, errDeskSlotTaken
			}
			title, _ := call.Value("title")
			r.mu.Lock()
			defer r.mu.Unlock()
			r.put = append(r.put, title)
			if author, signed := call.Value("author"); signed {
				r.authors = append(r.authors, author)
			}
			return contracts.OperationOutput{}, nil
		}),
		contracts.NewOperation(contracts.OperationSpec{Resource: contracts.ResourceConnection, Name: "invite", Help: "desk.op.invite", Effect: contracts.EffectAdmin, Params: []contracts.OperationParam{account, field("agenda"), field("event"), field("emails")}},
			func(_ context.Context, r *memoryRemote, _ contracts.OperationCall) (contracts.OperationOutput, error) {
				r.mu.Lock()
				defer r.mu.Unlock()
				r.invites++
				return contracts.OperationOutput{}, nil
			}),
	)
}

var errDeskSlotTaken = errors.New("desk: the slot is taken by a scheduled run")

func deskSlotTaken(call contracts.OperationCall) bool {
	fromText, _ := call.Value("from")
	toText, _ := call.Value("to")
	from, errFrom := time.Parse(time.RFC3339, fromText)
	to, errTo := time.Parse(time.RFC3339, toText)
	if errFrom != nil || errTo != nil {
		return true
	}
	for _, occupation := range call.Occupations {
		if occupation.Start.Before(to) && occupation.Start.Add(time.Minute).After(from) {
			return true
		}
	}
	return false
}

func newDeskRig(t *testing.T) (connRig, *memoryRemote) {
	t.Helper()
	remote := &memoryRemote{}
	return newConnectorRig(t, deskOperations(remote), connectors.Instance{Name: "work", Kind: "memory", Default: connectors.AccessWrite}), remote
}

func proposeRevue(t *testing.T, rig connRig) string {
	t.Helper()
	done := rig.dispatchAsync(t, slices.Concat([]string{deskFamily, "propose-put", "work"}, revueWindow()))
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("propose-put: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("propose-put waited for an answer: a proposal must write nothing and ask nothing")
	}
	listed, err := operatorDispatch(t, rig, deskFamily, "proposals")
	id := proposalIDPattern.FindString(listed)
	if err != nil || id == "" {
		t.Fatalf("desk proposals = %q, %v, want the proposal just made", listed, err)
	}
	return id
}

func revueWindow() []string {
	return []string{"--agenda", "primary", "--title", "Revue", "--from", "2027-03-01T09:00:00+01:00", "--to", "2027-03-01T10:00:00+01:00", "--zone", "Europe/Paris"}
}

func operatorDispatch(t *testing.T, rig connRig, argv ...string) (string, error) {
	t.Helper()
	res, err := rig.hub.Dispatch(WithLocalOperator(t.Context()), argv)
	if err != nil {
		return "", err
	}
	text, isText := res.Data().(string)
	if !isText {
		return "", nil
	}
	return text, nil
}

func deskTools(t *testing.T, rig connRig) map[string]bool {
	t.Helper()
	specs, err := rig.hub.reg.Specs(i18n.English)
	if err != nil && !errors.Is(err, clitext.ErrUndeclaredKey) {
		t.Fatal(err)
	}
	tools := make(map[string]bool)
	for _, spec := range specs {
		if spec.Path[0] == deskFamily {
			tools[strings.Join(spec.Path, " ")] = spec.Tool
		}
	}
	return tools
}

func TestAProposalWritesNothingAndAsksTheOperatorNothing(t *testing.T) {
	rig, remote := newDeskRig(t)
	id := proposeRevue(t, rig)
	if pending := pendingApprovals(rig.approvals, nil); len(pending) != 0 {
		t.Fatalf("a proposal asked the operator: %+v", pending)
	}
	if put, invites := remote.snapshot(); len(put) != 0 || invites != 0 {
		t.Fatalf("a proposal reached the remote: put %v, invites %d", put, invites)
	}
	listed, err := operatorDispatch(t, rig, deskFamily, "proposals")
	if err != nil || !strings.Contains(listed, id) || !strings.Contains(listed, "title=Revue") || !strings.Contains(listed, "put") {
		t.Fatalf("desk proposals = %q, %v, want the waiting put proposal %s", listed, err, id)
	}
}

func TestOnlyTheOperatorGivesAParameterKeptForThem(t *testing.T) {
	rig, remote := newDeskRig(t)
	signed := append(revueWindow(), "--author", "someone-else")
	refused := rig.refusalWithoutAQuestion(t, slices.Concat([]string{deskFamily, "propose-put", "work"}, signed)...)
	if refused == nil || !strings.Contains(refused.Error(), connectors.ErrOperatorOnlyParam.Error()) {
		t.Fatalf("propose-put signed by a session: %v, want ErrOperatorOnlyParam", refused)
	}
	listed, err := operatorDispatch(t, rig, deskFamily, "proposals")
	if err != nil || proposalIDPattern.MatchString(listed) {
		t.Fatalf("desk proposals = %q, %v, want none kept", listed, err)
	}
	if _, err := operatorDispatch(t, rig, slices.Concat([]string{deskFamily, "put", "work"}, signed)...); err != nil {
		t.Fatalf("the operator signing a put: %v", err)
	}
	if put, _ := remote.snapshot(); !slices.Equal(put, []string{"Revue"}) {
		t.Fatalf("put = %v, want the one of the operator", put)
	}
	if authors := remote.signedBy(); !slices.Equal(authors, []string{"someone-else"}) {
		t.Fatalf("authors = %q, want the one the operator gave", authors)
	}
}

func TestKeepRunsTheProposalAsTheOperatorAndRemovesIt(t *testing.T) {
	rig, remote := newDeskRig(t)
	id := proposeRevue(t, rig)
	rig.refusedWithoutAQuestion(t, deskFamily, "keep", id)
	if _, err := operatorDispatch(t, rig, deskFamily, "keep", id); err != nil {
		t.Fatalf("keep: %v", err)
	}
	if put, invites := remote.snapshot(); !slices.Equal(put, []string{"Revue"}) || invites != 0 {
		t.Fatalf("keep put %v and invited %d, want the event Revue and no invitation", put, invites)
	}
	listed, err := operatorDispatch(t, rig, deskFamily, "proposals")
	if err != nil || strings.Contains(listed, id) {
		t.Fatalf("desk proposals = %q, %v, want the kept proposal removed", listed, err)
	}
}

func TestIgnoreRemovesAProposalWithoutWritingAndAnAgentMayNotIgnoreIt(t *testing.T) {
	rig, remote := newDeskRig(t)
	id := proposeRevue(t, rig)
	rig.refusedWithoutAQuestion(t, deskFamily, "ignore", id)
	if _, err := operatorDispatch(t, rig, deskFamily, "ignore", id); err != nil {
		t.Fatalf("ignore: %v", err)
	}
	if put, invites := remote.snapshot(); len(put) != 0 || invites != 0 {
		t.Fatalf("ignore reached the remote: put %v, invites %d", put, invites)
	}
	listed, err := operatorDispatch(t, rig, deskFamily, "proposals")
	if err != nil || strings.Contains(listed, id) {
		t.Fatalf("desk proposals = %q, %v, want the ignored proposal removed", listed, err)
	}
}

func TestProposalsAreOperatorOnlyForAgentsAndStewards(t *testing.T) {
	rig, _ := newDeskRig(t)
	id := proposeRevue(t, rig)
	listed, err := operatorDispatch(t, rig, deskFamily, "proposals")
	if err != nil || !strings.Contains(listed, id) {
		t.Fatalf("operator desk proposals = %q, %v, want the proposal %s waiting", listed, err, id)
	}
	rig.refusedWithoutAQuestion(t, deskFamily, "proposals")
	if _, err := rig.store.SetRole("session:s1", "steward", ""); err != nil {
		t.Fatal(err)
	}
	rig.refusedWithoutAQuestion(t, deskFamily, "proposals")
	if tool := deskTools(t, rig)["desk proposals"]; tool {
		t.Fatal("desk proposals is an agent tool, want operator only")
	}
}

func TestAnOperationThatIsNotProposableHasNoProposeVerb(t *testing.T) {
	rig, remote := newDeskRig(t)
	if _, err := rig.dispatch(t, slices.Concat([]string{deskFamily, "propose-events", "work"}, revueWindow())...); err == nil {
		t.Fatal("propose-events ran: the events operation is not proposable")
	}
	if put, _ := remote.snapshot(); len(put) != 0 {
		t.Fatalf("a non proposable operation was proposed and wrote %v", put)
	}
}

func TestAProposalWhoseOperationIsNoLongerProposableIsNotKept(t *testing.T) {
	rig, remote := newDeskRig(t)
	if err := newProposalLedger(rig.catalog.Dir()).add(proposal{ID: "stale", Operation: "events", Target: "work", Created: "2027-03-01T00:00:00Z"}, maxWaitingProposals); err != nil {
		t.Fatal(err)
	}
	if _, err := operatorDispatch(t, rig, deskFamily, "keep", "stale"); !errors.Is(err, errConnectorProposalOperation) {
		t.Fatalf("keep of a proposal on a non proposable operation: %v, want the operation refusal", err)
	}
	if put, _ := remote.snapshot(); len(put) != 0 {
		t.Fatalf("keep ran a non proposable operation: put %v", put)
	}
	listed, err := operatorDispatch(t, rig, deskFamily, "proposals")
	if err != nil || !strings.Contains(listed, "stale") {
		t.Fatalf("desk proposals = %q, %v, want the refused proposal still waiting", listed, err)
	}
}

func TestInviteIsNeverAskedAndNeverReachesTheRemoteFromASession(t *testing.T) {
	rig, remote := newDeskRig(t)
	inviteArgs := []string{deskFamily, "invite", "work", "--agenda", "primary", "--event", "e1", "--emails", "guest@example.com"}
	rig.refusedWithoutAQuestion(t, inviteArgs...)
	if _, err := rig.store.SetRole("session:s1", "steward", ""); err != nil {
		t.Fatal(err)
	}
	rig.refusedWithoutAQuestion(t, inviteArgs...)
	if _, invites := remote.snapshot(); invites != 0 {
		t.Fatalf("a session invited %d guests", invites)
	}
	tools := deskTools(t, rig)
	if tool, declared := tools["desk invite"]; !declared || tool {
		t.Fatalf("desk invite: declared %v, agent tool %v, want declared and never an agent tool", declared, tool)
	}
}

func TestProposalVerbsAreClassedAsTheirKindOfAccess(t *testing.T) {
	hosted := newConnectorHost(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, t.TempDir(), &noticeSlot{}, []*contracts.Connector{deskOperations(&memoryRemote{})})
	for _, path := range [][]string{{deskFamily, "invite"}, {deskFamily, "keep"}, {deskFamily, "ignore"}, {deskFamily, "proposals"}} {
		if got := hosted.class(path); got != authz.ConnectorOperatorOnly {
			t.Errorf("%v: class %v, want operator only", path, got)
		}
	}
	if got := hosted.class([]string{deskFamily, "propose-put"}); got != authz.ConnectorPropose {
		t.Errorf("desk propose-put: class %v, want propose", got)
	}
	if got := hosted.class([]string{deskFamily, "put"}); got != authz.ConnectorAsk {
		t.Errorf("desk put: class %v, want ask", got)
	}
}

func TestAReadOnlyDeviceIsRefusedOnInviteWriteKeepAndIgnore(t *testing.T) {
	rig, remote := newDeskRig(t)
	id := proposeRevue(t, rig)
	if err := rig.store.AddPerson(state.Person{ID: "alex"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.store.LinkIdentities("alex", []string{"device:laptop"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.store.SetRole("device:laptop", "viewer", ""); err != nil {
		t.Fatal(err)
	}
	ctx := withIdentityPrincipal(t.Context(), authz.DevicePrincipal("laptop"))
	if _, err := rig.hub.Dispatch(ctx, []string{deskFamily, "events", "work", "--from", "2027-03-01T00:00:00Z", "--to", "2027-03-02T00:00:00Z", "--zone", "UTC"}); err == nil {
		t.Fatal("a read-only device read the agenda with no connection granting it to it, want a refusal")
	}
	if _, err := rig.dispatch(t, slices.Concat([]string{deskFamily, "propose-put", "work"}, revueWindow())...); err != nil {
		t.Fatalf("second propose: %v", err)
	}
	listed, err := operatorDispatch(t, rig, deskFamily, "proposals")
	if err != nil {
		t.Fatalf("desk proposals: %v", err)
	}
	others := slices.DeleteFunc(proposalIDPattern.FindAllString(listed, -1), func(found string) bool { return found == id })
	if len(others) != 1 {
		t.Fatalf("desk proposals = %q, want one more proposal besides %s", listed, id)
	}
	writes := [][]string{
		{deskFamily, "invite", "work", "--agenda", "primary", "--event", "e1", "--emails", "guest@example.com"},
		slices.Concat([]string{deskFamily, "put", "work"}, revueWindow()),
		{deskFamily, "keep", id},
		{deskFamily, "ignore", others[0]},
	}
	for _, argv := range writes {
		if _, dispatchErr := rig.hub.Dispatch(ctx, argv); dispatchErr == nil {
			t.Errorf("%v ran for a read-only device, want a refusal", argv)
		}
	}
	if put, invites := remote.snapshot(); len(put) != 0 || invites != 0 {
		t.Fatalf("a read-only device reached the remote: put %v, invites %d", put, invites)
	}
	if pending := pendingApprovals(rig.approvals, nil); len(pending) != 0 {
		t.Fatalf("a read-only device asked the operator: %+v", pending)
	}
	listed, err = operatorDispatch(t, rig, deskFamily, "proposals")
	if err != nil || !strings.Contains(listed, id) {
		t.Fatalf("desk proposals = %q, %v, want %s still waiting after the refused writes", listed, err, id)
	}
}

func TestAnOperationThatIsProposableCannotRunFromASessionButTheOperatorCan(t *testing.T) {
	rig, remote := newDeskRig(t)
	putArgs := slices.Concat([]string{deskFamily, "put", "work"}, revueWindow())
	select {
	case err := <-rig.dispatchAsync(t, putArgs):
		if err == nil {
			t.Fatal("a session's put ran, want a refusal")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a session's put waited for an answer: the refusal must come before any question")
	}
	if pending := pendingApprovals(rig.approvals, nil); len(pending) != 0 {
		t.Fatalf("a session's put asked the operator: %+v", pending)
	}
	if put, _ := remote.snapshot(); len(put) != 0 {
		t.Fatalf("a session put %v, want no write", put)
	}
	if _, err := operatorDispatch(t, rig, putArgs...); err != nil {
		t.Fatalf("operator put: %v", err)
	}
	if put, _ := remote.snapshot(); !slices.Equal(put, []string{"Revue"}) {
		t.Fatalf("operator put wrote %v, want the event Revue", put)
	}
}

func TestAClaimedProposalCannotBeClaimedTwice(t *testing.T) {
	rig, _ := newDeskRig(t)
	id := proposeRevue(t, rig)
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), rig.store, rig.partDir, &noticeSlot{}, deskOperations(&memoryRemote{}))
	if _, err := verbs.claim(id); err != nil {
		t.Fatalf("first claim: %v", err)
	}
	if _, err := verbs.claim(id); !errors.Is(err, errConnectorProposalBusy) {
		t.Fatalf("second claim = %v, want the proposal busy while it is being decided", err)
	}
	verbs.release(id)
	if _, err := verbs.claim(id); err != nil {
		t.Fatalf("claim after release: %v", err)
	}
}

func TestEventsHandTheHostOccupationsOfItsWindowAndNotThePausedSchedules(t *testing.T) {
	rig, remote := newDeskRig(t)
	for _, sched := range []schedule.Schedule{
		{Name: "nightly", Task: "revue", Every: "24h", CreatedAt: "2027-02-28T09:00:00Z"},
		{Name: "muted", Task: "revue", Every: "24h", CreatedAt: "2027-02-28T09:00:00Z", Paused: true},
	} {
		if err := rig.store.PutSchedule(sched); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := rig.dispatch(t, deskFamily, "events", "work", "--from", "2027-03-01T00:00:00Z", "--to", "2027-03-03T00:00:00Z", "--zone", "UTC"); err != nil {
		t.Fatalf("desk events: %v", err)
	}
	occupations, capped := remote.occupations()
	want := []contracts.Occupation{
		{Start: utc(9).AddDate(0, 0, 0), Title: "nightly", Origin: contracts.OccupationOriginSchedule},
		{Start: utc(9).AddDate(0, 0, 1), Title: "nightly", Origin: contracts.OccupationOriginSchedule},
	}
	if capped || len(occupations) != len(want) {
		t.Fatalf("occupations = %+v capped %v, want %+v", occupations, capped, want)
	}
	for index := range want {
		if !occupations[index].Start.Equal(want[index].Start) || occupations[index].Title != want[index].Title || occupations[index].Origin != want[index].Origin {
			t.Errorf("occupation %d = %+v, want %+v", index, occupations[index], want[index])
		}
	}
}

func TestOccupationsAboveTheLimitAreCutAndSaidSo(t *testing.T) {
	rig, remote := newDeskRig(t)
	if err := rig.store.PutSchedule(schedule.Schedule{Name: "minutely", Task: "revue", Every: "1m", CreatedAt: "2027-02-28T09:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.dispatch(t, deskFamily, "events", "work", "--from", "2027-03-01T00:00:00Z", "--to", "2027-03-02T00:00:00Z", "--zone", "UTC"); err != nil {
		t.Fatalf("desk events: %v", err)
	}
	occupations, capped := remote.occupations()
	if len(occupations) != occupationLimit || !capped {
		t.Fatalf("occupations: %d handed, capped %v, want %d handed and capped", len(occupations), capped, occupationLimit)
	}
}

func TestAScheduleThatStartsAfterTheWindowIsNotHanded(t *testing.T) {
	rig, remote := newDeskRig(t)
	if err := rig.store.PutSchedule(schedule.Schedule{Name: "late", Task: "revue", Every: "24h", CreatedAt: "2027-03-05T09:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.dispatch(t, deskFamily, "events", "work", "--from", "2027-03-01T00:00:00Z", "--to", "2027-03-03T00:00:00Z", "--zone", "UTC"); err != nil {
		t.Fatalf("desk events: %v", err)
	}
	if occupations, capped := remote.occupations(); len(occupations) != 0 || capped {
		t.Fatalf("occupations %+v capped %v, want none for a schedule that starts after the window", occupations, capped)
	}
}

func TestAnOccurrenceAtTheEndOfTheWindowIsNotHanded(t *testing.T) {
	rig, remote := newDeskRig(t)
	if err := rig.store.PutSchedule(schedule.Schedule{Name: "nightly", Task: "revue", Every: "24h", CreatedAt: "2027-02-28T09:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.dispatch(t, deskFamily, "events", "work", "--from", "2027-03-01T00:00:00Z", "--to", "2027-03-02T09:00:00Z", "--zone", "UTC"); err != nil {
		t.Fatalf("desk events: %v", err)
	}
	occupations, capped := remote.occupations()
	if capped || len(occupations) != 1 || !occupations[0].Start.Equal(utc(9)) {
		t.Fatalf("occupations %+v capped %v, want only the run of 2027-03-01 09:00, the end of the window excluded", occupations, capped)
	}
}

func TestSixSchedulesWithTiesAreHandedInStartOrder(t *testing.T) {
	rig, remote := newDeskRig(t)
	for _, sched := range []schedule.Schedule{
		{Name: "a", Task: "revue", Every: "1h", CreatedAt: "2027-02-28T00:00:00Z"},
		{Name: "b", Task: "revue", Every: "1h", CreatedAt: "2027-02-28T00:10:00Z"},
		{Name: "c", Task: "revue", Every: "1h", CreatedAt: "2027-02-28T00:20:00Z"},
		{Name: "d", Task: "revue", Every: "1h", CreatedAt: "2027-02-28T00:10:00Z"},
		{Name: "e", Task: "revue", Every: "1h", CreatedAt: "2027-02-28T00:00:00Z"},
		{Name: "f", Task: "revue", Every: "1h", CreatedAt: "2027-02-28T00:30:00Z"},
	} {
		if err := rig.store.PutSchedule(sched); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := rig.dispatch(t, deskFamily, "events", "work", "--from", "2027-03-01T00:00:00Z", "--to", "2027-03-01T03:00:00Z", "--zone", "UTC"); err != nil {
		t.Fatalf("desk events: %v", err)
	}
	occupations, capped := remote.occupations()
	want := []struct {
		minute int
		title  string
	}{
		{0, "a"},
		{0, "e"},
		{10, "b"},
		{10, "d"},
		{20, "c"},
		{30, "f"},
		{60, "a"},
		{60, "e"},
		{70, "b"},
		{70, "d"},
		{80, "c"},
		{90, "f"},
		{120, "a"},
		{120, "e"},
		{130, "b"},
		{130, "d"},
		{140, "c"},
		{150, "f"},
	}
	if capped || len(occupations) != len(want) {
		t.Fatalf("occupations: %d handed, capped %v, want %d handed and not capped", len(occupations), capped, len(want))
	}
	for index, expected := range want {
		start := utc(0).Add(time.Duration(expected.minute) * time.Minute)
		if !occupations[index].Start.Equal(start) || occupations[index].Title != expected.title {
			t.Fatalf("occupation %d = %s at %v, want %s at %v", index, occupations[index].Title, occupations[index].Start, expected.title, start)
		}
	}
}

func TestOccupationsFollowStableReferenceForEveryStartPattern(t *testing.T) {
	for count := 1; count <= 6; count++ {
		for _, offsets := range startPatterns([]int{0, 10, 20, 30}, count) {
			checkOccupationOrder(t, offsets)
		}
	}
	for _, offsets := range startPatterns([]int{0, 10, 20, 30, 40}, 6) {
		checkOccupationOrder(t, offsets)
	}
}

func startPatterns(values []int, length int) [][]int {
	if length == 0 {
		return [][]int{nil}
	}
	var patterns [][]int
	for _, shorter := range startPatterns(values, length-1) {
		for _, value := range values {
			patterns = append(patterns, append(slices.Clone(shorter), value))
		}
	}
	return patterns
}

func checkOccupationOrder(t *testing.T, offsets []int) {
	t.Helper()
	schedules := make([]schedule.Schedule, len(offsets))
	var want []contracts.Occupation
	for index, offset := range offsets {
		name := "s" + strconv.Itoa(index)
		schedules[index] = schedule.Schedule{
			Name:      name,
			Task:      "revue",
			Every:     "1h",
			CreatedAt: utc(0).Add(-24*time.Hour + time.Duration(offset)*time.Minute).Format(time.RFC3339),
		}
		start := utc(0).Add(time.Duration(offset) * time.Minute)
		for hour := range 3 {
			want = append(want, contracts.Occupation{Start: start.Add(time.Duration(hour) * time.Hour), Title: name})
		}
	}
	slices.SortStableFunc(want, func(left, right contracts.Occupation) int {
		return left.Start.Compare(right.Start)
	})
	v := &connectorVerbs{store: &state.State{Schedules: schedules}}
	got, capped := v.occupationsIn(utc(0), utc(3))
	if capped || len(got) != len(want) {
		t.Fatalf("starts %v: %d handed, capped %v, want %d handed and not capped", offsets, len(got), capped, len(want))
	}
	for index := range want {
		if !got[index].Start.Equal(want[index].Start) || got[index].Title != want[index].Title {
			t.Fatalf("starts %v: occupation %d = %s at %v, want %s at %v", offsets, index, got[index].Title, got[index].Start, want[index].Title, want[index].Start)
		}
	}
}

func TestSchedulesWithTheSameStartAreCutInCreationOrder(t *testing.T) {
	rig, remote := newDeskRig(t)
	for _, name := range []string{"first", "second"} {
		if err := rig.store.PutSchedule(schedule.Schedule{Name: name, Task: "revue", Every: "1m", CreatedAt: "2027-02-28T09:00:00Z"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := rig.dispatch(t, deskFamily, "events", "work", "--from", "2027-03-01T00:00:00Z", "--to", "2027-03-02T00:00:00Z", "--zone", "UTC"); err != nil {
		t.Fatalf("desk events: %v", err)
	}
	occupations, capped := remote.occupations()
	if !capped || len(occupations) != occupationLimit {
		t.Fatalf("occupations: %d handed, capped %v, want %d handed and capped", len(occupations), capped, occupationLimit)
	}
	titles := []string{"first", "second"}
	for index, occupation := range occupations {
		wantTitle := titles[index%2]
		wantStart := utc(0).Add(time.Duration(index/2) * time.Minute)
		if occupation.Title != wantTitle || !occupation.Start.Equal(wantStart) {
			t.Fatalf("occupation %d = %s at %v, want %s at %v", index, occupation.Title, occupation.Start, wantTitle, wantStart)
		}
	}
}

func TestAWindowThatIsReversedOrTooLongIsNotGivenOccupations(t *testing.T) {
	rig, remote := newDeskRig(t)
	if err := rig.store.PutSchedule(schedule.Schedule{Name: "nightly", Task: "revue", Every: "24h", CreatedAt: "2027-02-28T09:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	for _, window := range [][]string{
		{"--from", "2027-03-02T00:00:00Z", "--to", "2027-03-01T00:00:00Z"},
		{"--from", "2027-03-01T00:00:00Z", "--to", "2027-04-03T00:00:00Z"},
	} {
		remote.occupations()
		if _, err := rig.dispatch(t, append([]string{deskFamily, "events", "work", "--zone", "UTC"}, window...)...); err != nil {
			t.Fatalf("desk events %v: %v", window, err)
		}
		if occupations, capped := remote.occupations(); len(occupations) != 0 || capped {
			t.Errorf("window %v: occupations %+v capped %v, want none", window, occupations, capped)
		}
	}
}

func TestAProposalKeptOnAnExistingEventIsStillRunAsTheOperatorAsks(t *testing.T) {
	rig, remote := newDeskRig(t)
	id := proposeRevue(t, rig)
	if _, err := operatorDispatch(t, rig, deskFamily, "keep", id); err != nil {
		t.Fatalf("keep: %v", err)
	}
	if put, _ := remote.snapshot(); !slices.Equal(put, []string{"Revue"}) {
		t.Fatalf("keep put %v, want the event Revue once", put)
	}
}

func TestAProposalTheSessionMayNotMakeIsRefusedWithoutAQuestion(t *testing.T) {
	remote := &memoryRemote{}
	rig := newConnectorRig(t, deskOperations(remote), connectors.Instance{Name: "work", Kind: "memory", Default: connectors.AccessRead})
	for _, instance := range []string{"work", "nowhere"} {
		argv := slices.Concat([]string{deskFamily, "propose-put", instance}, revueWindow())
		select {
		case err := <-rig.dispatchAsync(t, argv):
			if err == nil {
				t.Fatalf("propose-put %s was made, want a refusal", instance)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("propose-put %s waited for an answer: the refusal must come before any question", instance)
		}
	}
	if pending := pendingApprovals(rig.approvals, nil); len(pending) != 0 {
		t.Fatalf("a refused proposal asked the operator: %+v", pending)
	}
	if put, invites := remote.snapshot(); len(put) != 0 || invites != 0 {
		t.Fatalf("a refused proposal reached the remote: put %v, invites %d", put, invites)
	}
	listed, err := operatorDispatch(t, rig, deskFamily, "proposals")
	if err != nil || proposalIDPattern.MatchString(listed) {
		t.Fatalf("desk proposals = %q, %v, want no proposal waiting", listed, err)
	}
}

func TestAProposalIsRefusedOnceTheLedgerHoldsTheMaximum(t *testing.T) {
	rig, _ := newDeskRig(t)
	argv := slices.Concat([]string{deskFamily, "propose-put", "work"}, revueWindow())
	for range maxWaitingProposals {
		if _, err := rig.dispatch(t, argv...); err != nil {
			t.Fatalf("propose %d: %v", maxWaitingProposals, err)
		}
	}
	_, err := rig.dispatch(t, argv...)
	if err == nil || !strings.Contains(err.Error(), strconv.Itoa(maxWaitingProposals)) {
		t.Fatalf("propose beyond the maximum: err = %v, want a refusal naming %d", err, maxWaitingProposals)
	}
	listed, err := operatorDispatch(t, rig, deskFamily, "proposals")
	if err != nil || len(proposalIDPattern.FindAllString(listed, -1)) != maxWaitingProposals {
		t.Fatalf("desk proposals hold %d, want %d", len(proposalIDPattern.FindAllString(listed, -1)), maxWaitingProposals)
	}
}

func TestAnEventTitleCannotBreakItsLine(t *testing.T) {
	rig, _ := newDeskRig(t)
	id := proposeRevue(t, rig)
	listed, err := operatorDispatch(t, rig, deskFamily, "proposals")
	if err != nil || !strings.Contains(listed, id) || strings.Count(strings.TrimSpace(listed), "\n") != 0 {
		t.Fatalf("desk proposals = %q, %v, want one line for %s", listed, err, id)
	}
}

func TestProposalJSONCarriesItsOperation(t *testing.T) {
	raw, err := json.Marshal(proposal{ID: "p1", Operation: "put", Target: "work"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"operation":"put"`) {
		t.Fatalf("proposal JSON = %s, want the operation carried", raw)
	}
}

func utc(hour int) time.Time {
	return time.Date(2027, 3, 1, hour, 0, 0, 0, time.UTC)
}

func TestOccupationsOfEverySchedulePlayIntoTheFirstHundreds(t *testing.T) {
	rig, remote := newDeskRig(t)
	for _, sched := range []schedule.Schedule{
		{Name: "minutely", Task: "revue", Every: "1m", CreatedAt: "2027-02-28T09:00:00Z"},
		{Name: "hourly", Task: "revue", Every: "1h", CreatedAt: "2027-02-28T09:00:00Z"},
	} {
		if err := rig.store.PutSchedule(sched); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := rig.dispatch(t, deskFamily, "events", "work", "--from", "2027-03-01T00:00:00Z", "--to", "2027-03-01T06:00:00Z", "--zone", "UTC"); err != nil {
		t.Fatalf("desk events: %v", err)
	}
	occupations, capped := remote.occupations()
	if !capped || len(occupations) != occupationLimit {
		t.Fatalf("occupations: %d handed, capped %v, want %d handed and capped", len(occupations), capped, occupationLimit)
	}
	hourlyAtOne := utc(1)
	for _, occupation := range occupations {
		if occupation.Title == "hourly" && occupation.Start.Equal(hourlyAtOne) {
			return
		}
	}
	t.Fatalf("the hourly run of 01:00 is missing from the first %d occupations: a schedule scanned after the first one must still play in the window", occupationLimit)
}

func TestKeepRefusesASlotAScheduledRunTakesAndWritesNothing(t *testing.T) {
	rig, remote := newDeskRig(t)
	if err := rig.store.PutSchedule(schedule.Schedule{Name: "hourly", Task: "revue", Every: "1h", CreatedAt: "2027-02-28T08:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	id := proposeRevue(t, rig)
	if _, err := operatorDispatch(t, rig, deskFamily, "keep", id); err == nil {
		t.Fatal("keep on a slot a scheduled run takes was made, want a refusal")
	}
	if put, _ := remote.snapshot(); len(put) != 0 {
		t.Fatalf("keep wrote to the provider on a taken slot: %v", put)
	}
	listed, err := operatorDispatch(t, rig, deskFamily, "proposals")
	if err != nil || !strings.Contains(listed, id) {
		t.Fatalf("desk proposals = %q, %v, want the refused proposal still waiting", listed, err)
	}
}

func TestOccupationsReadsNoMoreRunsThanItHandsOver(t *testing.T) {
	rig, _ := newDeskRig(t)
	const denseSchedules = 400
	for index := range denseSchedules {
		if err := rig.store.PutSchedule(schedule.Schedule{Name: "dense-" + strconv.Itoa(index), Task: "revue", Every: "1m", CreatedAt: "2027-02-28T09:00:00Z"}); err != nil {
			t.Fatal(err)
		}
	}
	verbs := &connectorVerbs{store: rig.store}
	allocs := testing.AllocsPerRun(3, func() {
		occupations, capped := verbs.occupationsIn(utc(0), utc(6))
		if len(occupations) != occupationLimit || !capped {
			t.Fatalf("occupations: %d handed, capped %v", len(occupations), capped)
		}
	})
	if limit := float64(occupationLimit); allocs > limit {
		t.Fatalf("occupationsIn allocated %.0f times for %d dense schedules, want at most %.0f: the merge must stop at the global limit, not read the limit per schedule", allocs, denseSchedules, limit)
	}
}
