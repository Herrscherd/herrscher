//go:build !windows

package host

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
)

func abandonedWaitKey() string {
	return noticeTrace(contracts.Notice{Code: contracts.CodeTurnInterrupted})
}

func turnInterrupted(id string) abandonedWait {
	return abandonedWait{ID: id, Lang: i18n.English, Code: contracts.CodeTurnInterrupted}
}

type namedGateway struct {
	plainGateway

	kind string
}

func (g *namedGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: g.kind}
}

func timesSaid(lines []string, want string) int {
	count := 0
	for _, line := range lines {
		if line == want {
			count++
		}
	}
	return count
}

func TestAKilledDaemonLeavesItsWaitWithdrawnAndAbandoned(t *testing.T) {
	ledger := newOperatorPostLedger(t.TempDir())
	if err := ledger.save([]operatorPostRecord{
		{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-operator", Abandon: turnInterrupted("wait-1")},
		{Gateway: "lobby", Conversation: "hall", Message: "m-2", Token: "t-gateway", Abandon: turnInterrupted("wait-1")},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	operator := &operatorGateway{}
	lobby := &namedGateway{kind: "lobby"}

	if _, err := ledger.withdrawLeft(context.Background(), []Deps{{Gateway: operator}, {Gateway: lobby}}, nil); err != nil {
		t.Fatalf("withdrawLeft: %v", err)
	}

	if len(operator.withdrawn) != 1 || operator.withdrawn[0] != "m-1" {
		t.Fatalf("withdrawn = %v, want the operator's sign in notice m-1", operator.withdrawn)
	}
	if got := timesSaid(operator.received(), "chat: "+abandonedWaitKey()); got != 1 {
		t.Fatalf("the operator conversation received the abandoned wait %d times, want 1: %v", got, operator.received())
	}
	if got := timesSaid(lobby.received(), "lobby: "+abandonedWaitKey()); got != 1 {
		t.Fatalf("the gateway that cannot withdraw received the abandoned wait %d times, want 1: %v", got, lobby.received())
	}
	records, err := ledger.load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("records left after the restart = %+v, want none", records)
	}
}

func TestAKilledWaitIsAbandonedOncePerConversation(t *testing.T) {
	ledger := newOperatorPostLedger(t.TempDir())
	wait := turnInterrupted("wait-1")
	if err := ledger.save([]operatorPostRecord{
		{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-operator", Abandon: wait},
		{Gateway: "chat", Conversation: "room", Message: "m-2", Token: "t-gateway", Abandon: wait},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	operator := &operatorGateway{}

	if _, err := ledger.withdrawLeft(context.Background(), []Deps{{Gateway: operator}}, nil); err != nil {
		t.Fatalf("withdrawLeft: %v", err)
	}

	if len(operator.withdrawn) != 2 {
		t.Fatalf("withdrawn = %v, want both posts of the wait withdrawn", operator.withdrawn)
	}
	if got := timesSaid(operator.received(), "chat: "+abandonedWaitKey()); got != 1 {
		t.Fatalf("the conversation received the abandoned wait %d times, want 1: %v", got, operator.received())
	}
}

func TestTwoWaitsInOneConversationAreAbandonedOneEach(t *testing.T) {
	ledger := newOperatorPostLedger(t.TempDir())
	if err := ledger.save([]operatorPostRecord{
		{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-first", Abandon: turnInterrupted("wait-1")},
		{Gateway: "chat", Conversation: "room", Message: "m-2", Token: "t-second", Abandon: turnInterrupted("wait-2")},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	operator := &operatorGateway{}

	if _, err := ledger.withdrawLeft(context.Background(), []Deps{{Gateway: operator}}, nil); err != nil {
		t.Fatalf("withdrawLeft: %v", err)
	}

	if got := timesSaid(operator.received(), "chat: "+abandonedWaitKey()); got != 2 {
		t.Fatalf("the conversation received the abandoned waits %d times, want 2, one per wait: %v", got, operator.received())
	}
}

func TestAResumedWaitIsNotAbandonedAtTheNextStart(t *testing.T) {
	ledger := newOperatorPostLedger(t.TempDir())
	gateway := &namedGateway{kind: "lobby"}
	driver := newSessionDriver(clitext.NewMessages(), "alpha", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	table := &sessionTable{m: map[string]*sessionDriver{"alpha": driver}}

	forget := table.tellGatewaysRecorded(context.Background(), "alpha", contracts.Notice{Code: contracts.CodeMCPSignInRequired}, turnInterrupted("wait-2"), ledger)
	if recorded, err := ledger.load(); err != nil || len(recorded) != 1 {
		t.Fatalf("recorded = %+v, err %v, want the gateway notice recorded while the wait lasts", recorded, err)
	}
	forget(context.Background())

	if left, err := ledger.load(); err != nil || len(left) != 0 {
		t.Fatalf("ledger = %+v, err %v, want nothing left once the wait is resolved", left, err)
	}
	if _, err := ledger.withdrawLeft(context.Background(), []Deps{{Gateway: gateway}}, nil); err != nil {
		t.Fatalf("withdrawLeft: %v", err)
	}
	if got := timesSaid(gateway.received(), "lobby: "+abandonedWaitKey()); got != 0 {
		t.Fatalf("a resolved wait was abandoned at the next start %d times, want 0", got)
	}
}

func TestAFailedWithdrawalOfAResumedWaitIsNotAbandonedAtTheNextStart(t *testing.T) {
	dir := t.TempDir()
	operator := &operatorGateway{withdrawFails: 100}
	driver := newSessionDriver(clitext.NewMessages(), "alpha", []contracts.GatewaySet{{Gateway: operator}}, nil, nil, io.Discard)
	table := &sessionTable{m: map[string]*sessionDriver{"alpha": driver}}
	notice := operatorSignInNotice{table: table, ledger: newOperatorPostLedger(dir)}

	withdraw := notice.post(context.Background(), "alpha", contracts.Notice{Code: contracts.CodeMCPSignInRequired}, turnInterrupted("wait-3"))
	if withdraw(context.Background()) {
		t.Fatal("the resumed wait's post was withdrawn although the platform refused the withdrawal")
	}

	operator.withdrawFails = 0
	if _, err := newOperatorPostLedger(dir).withdrawLeft(context.Background(), []Deps{{Gateway: operator}}, nil); err != nil {
		t.Fatalf("withdrawLeft after the restart: %v", err)
	}
	if got := timesSaid(operator.received(), "chat: "+abandonedWaitKey()); got != 0 {
		t.Fatalf("a resumed wait was abandoned after the restart %d times, want 0: %v", got, operator.received())
	}
}

func TestAWithdrawalRefusedAtEveryRestartLeavesTheLedgerBounded(t *testing.T) {
	dir := t.TempDir()
	if err := newOperatorPostLedger(dir).save([]operatorPostRecord{
		{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-stuck"},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	operator := &operatorGateway{withdrawFails: 1 << 20}

	for range maxLeftAttempts + 1 {
		if _, err := newOperatorPostLedger(dir).withdrawLeft(context.Background(), []Deps{{Gateway: operator}}, nil); err != nil {
			t.Fatalf("withdrawLeft: %v", err)
		}
	}

	left, err := newOperatorPostLedger(dir).load()
	if err != nil || len(left) != 0 {
		t.Fatalf("ledger = %+v, err %v, want the record purged after %d refused withdrawals", left, err, maxLeftAttempts)
	}
}

func TestAWithdrawalRefusedOnceIsRetriedAtTheNextRestart(t *testing.T) {
	dir := t.TempDir()
	if err := newOperatorPostLedger(dir).save([]operatorPostRecord{
		{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-once"},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	operator := &operatorGateway{withdrawFails: 2}

	if _, err := newOperatorPostLedger(dir).withdrawLeft(context.Background(), []Deps{{Gateway: operator}}, nil); err != nil {
		t.Fatalf("first withdrawLeft: %v", err)
	}
	left, err := newOperatorPostLedger(dir).load()
	if err != nil || len(left) != 1 {
		t.Fatalf("ledger = %+v, err %v, want the refused record kept for the next restart", left, err)
	}

	operator.withdrawFails = 0
	if _, err := newOperatorPostLedger(dir).withdrawLeft(context.Background(), []Deps{{Gateway: operator}}, nil); err != nil {
		t.Fatalf("second withdrawLeft: %v", err)
	}
	if left, err := newOperatorPostLedger(dir).load(); err != nil || len(left) != 0 {
		t.Fatalf("ledger = %+v, err %v, want nothing left after the withdrawal", left, err)
	}
}

var errPostRefused = errors.New("the platform refused the post")

type abandonRefusingGateway struct {
	*operatorGateway
}

func (g abandonRefusingGateway) PostNoticeForOperator(context.Context, contracts.Conversation, i18n.Language, contracts.Notice) (contracts.MessageID, error) {
	return "", errPostRefused
}

func TestAPartlyDoneWaitIsDroppedOnceItsRestartsRunOut(t *testing.T) {
	dir := t.TempDir()
	if err := newOperatorPostLedger(dir).save([]operatorPostRecord{
		{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-partial", Abandon: turnInterrupted("wait-9")},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	operator := &operatorGateway{}
	gateway := abandonRefusingGateway{operator}

	for range maxLeftAttempts + 1 {
		if _, err := newOperatorPostLedger(dir).withdrawLeft(context.Background(), []Deps{{Gateway: gateway}}, nil); err != nil {
			t.Fatalf("withdrawLeft: %v", err)
		}
	}

	left, err := newOperatorPostLedger(dir).load()
	if err != nil || len(left) != 0 {
		t.Fatalf("ledger = %+v, err %v, want the partly done post dropped after %d refused restarts", left, err, maxLeftAttempts)
	}
	if strings.Contains(logs.String(), "was not withdrawn") {
		t.Fatalf("the log says the withdrawal failed although it succeeded: %s", logs.String())
	}
	if !strings.Contains(logs.String(), "dropped from the ledger after its withdrawal or its abandoned notice was refused") {
		t.Fatalf("the purge warning does not say what was refused: %s", logs.String())
	}
}

func TestAWithdrawalRefusedAfterTheAbandonIsRetriedAloneAtTheNextRestart(t *testing.T) {
	dir := t.TempDir()
	if err := newOperatorPostLedger(dir).save([]operatorPostRecord{
		{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-after", Abandon: turnInterrupted("wait-4")},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	operator := &operatorGateway{withdrawFails: 2}

	if _, err := newOperatorPostLedger(dir).withdrawLeft(context.Background(), []Deps{{Gateway: operator}}, nil); err != nil {
		t.Fatalf("first withdrawLeft: %v", err)
	}
	left, err := newOperatorPostLedger(dir).load()
	if err != nil || len(left) != 1 || left[0].Abandon.Code != 0 {
		t.Fatalf("ledger = %+v, err %v, want the refused withdrawal kept with its abandoned message disarmed", left, err)
	}

	operator.withdrawFails = 0
	if _, err := newOperatorPostLedger(dir).withdrawLeft(context.Background(), []Deps{{Gateway: operator}}, nil); err != nil {
		t.Fatalf("second withdrawLeft: %v", err)
	}
	if left, err := newOperatorPostLedger(dir).load(); err != nil || len(left) != 0 {
		t.Fatalf("ledger = %+v, err %v, want nothing left after the retried withdrawal", left, err)
	}
	if got := timesSaid(operator.received(), "chat: "+abandonedWaitKey()); got != 1 {
		t.Fatalf("the abandoned message was posted %d times, want 1: %v", got, operator.received())
	}
}

type postRefusingGateway struct {
	*operatorGateway

	refusals int
}

func (g *postRefusingGateway) PostNoticeForOperator(ctx context.Context, conv contracts.Conversation, lang i18n.Language, notice contracts.Notice) (contracts.MessageID, error) {
	if g.refusals > 0 {
		g.refusals--
		return "", errPostRefused
	}
	return g.operatorGateway.PostNoticeForOperator(ctx, conv, lang, notice)
}

func TestAWithdrawnEntryWhoseAbandonIsRefusedIsSettledAtTheNextStartWithoutAnotherWithdrawal(t *testing.T) {
	dir := t.TempDir()
	if err := newOperatorPostLedger(dir).save([]operatorPostRecord{
		{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-n1", Abandon: turnInterrupted("wait-6")},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	operator := &operatorGateway{}
	gateway := &postRefusingGateway{operatorGateway: operator, refusals: 1}

	if _, err := newOperatorPostLedger(dir).withdrawLeft(context.Background(), []Deps{{Gateway: gateway}}, nil); err != nil {
		t.Fatalf("first withdrawLeft: %v", err)
	}
	if left, err := newOperatorPostLedger(dir).load(); err != nil || len(left) != 1 {
		t.Fatalf("ledger = %+v, err %v, want the entry kept while its abandoned message is refused", left, err)
	}

	operator.withdrawFails = 1 << 20
	if _, err := newOperatorPostLedger(dir).withdrawLeft(context.Background(), []Deps{{Gateway: gateway}}, nil); err != nil {
		t.Fatalf("second withdrawLeft: %v", err)
	}
	if left, err := newOperatorPostLedger(dir).load(); err != nil || len(left) != 0 {
		t.Fatalf("ledger = %+v, err %v, want the entry settled once its abandoned message goes out, without a second withdrawal", left, err)
	}
	if got := timesSaid(operator.received(), "chat: "+abandonedWaitKey()); got != 1 {
		t.Fatalf("the abandoned message was posted %d times, want 1: %v", got, operator.received())
	}
}

type messageRefusingGateway struct {
	*operatorGateway

	refused contracts.MessageID
}

func (g *messageRefusingGateway) WithdrawForOperator(ctx context.Context, conv contracts.Conversation, msg contracts.MessageID) error {
	if msg == g.refused {
		return errWithdrawRefused
	}
	return g.operatorGateway.WithdrawForOperator(ctx, conv, msg)
}

func TestARefusedWithdrawalOfASecondRecordOfTheSameWaitIsRetriedAloneWithOneAbandonedMessage(t *testing.T) {
	dir := t.TempDir()
	wait := turnInterrupted("wait-5")
	if err := newOperatorPostLedger(dir).save([]operatorPostRecord{
		{Gateway: "chat", Conversation: "room", Message: "m-ok", Token: "t-ok", Abandon: wait},
		{Gateway: "chat", Conversation: "room", Message: "m-refused", Token: "t-refused", Abandon: wait},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	gateway := &messageRefusingGateway{operatorGateway: &operatorGateway{}, refused: "m-refused"}

	if _, err := newOperatorPostLedger(dir).withdrawLeft(context.Background(), []Deps{{Gateway: gateway}}, nil); err != nil {
		t.Fatalf("first withdrawLeft: %v", err)
	}
	left, err := newOperatorPostLedger(dir).load()
	if err != nil || len(left) != 1 || left[0].Token != "t-refused" || left[0].Abandon.Code != 0 || left[0].Attempts != 1 {
		t.Fatalf("ledger = %+v, err %v, want only the refused record kept, with its abandoned message disarmed and one attempt", left, err)
	}

	gateway.refused = ""
	if _, err := newOperatorPostLedger(dir).withdrawLeft(context.Background(), []Deps{{Gateway: gateway}}, nil); err != nil {
		t.Fatalf("second withdrawLeft: %v", err)
	}
	if left, err := newOperatorPostLedger(dir).load(); err != nil || len(left) != 0 {
		t.Fatalf("ledger = %+v, err %v, want nothing left after the retried withdrawal", left, err)
	}
	if got := timesSaid(gateway.received(), "chat: "+abandonedWaitKey()); got != 1 {
		t.Fatalf("the abandoned message was posted %d times across both starts, want 1: %v", got, gateway.received())
	}
}

func TestAGatewayThatCannotWithdrawSettlesItsEntryOnceItsAbandonedMessageIsPosted(t *testing.T) {
	dir := t.TempDir()
	if err := newOperatorPostLedger(dir).save([]operatorPostRecord{
		{Gateway: "lobby", Conversation: "hall", Message: "m-2", Token: "t-lobby", Abandon: turnInterrupted("wait-7")},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	lobby := &namedGateway{kind: "lobby"}

	if _, err := newOperatorPostLedger(dir).withdrawLeft(context.Background(), []Deps{{Gateway: lobby}}, nil); err != nil {
		t.Fatalf("withdrawLeft: %v", err)
	}
	if left, err := newOperatorPostLedger(dir).load(); err != nil || len(left) != 0 {
		t.Fatalf("ledger = %+v, err %v, want the entry settled: a gateway that cannot withdraw has nothing left to retry", left, err)
	}
	if got := timesSaid(lobby.received(), "lobby: "+abandonedWaitKey()); got != 1 {
		t.Fatalf("the abandoned message was posted %d times, want 1: %v", got, lobby.received())
	}
}

func TestTheFifthRefusalOfATurnMessageWarnsTheOperatorOnceAtTheRestart(t *testing.T) {
	dir := t.TempDir()
	if err := newOperatorPostLedger(dir).save([]operatorPostRecord{
		{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-undrawn"},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	operator := &operatorGateway{withdrawFails: 1 << 20}
	notices := operatorThrough(sessionOwning(operator))
	warnings := 0
	notices.bind(func(_ string, notice contracts.Notice) {
		if notice.Code == contracts.CodeOperatorPostUndrawn {
			warnings++
			if !slices.Contains(notice.Args, contracts.Text(noticeParamFamily, noticeRunFamily)) {
				t.Fatalf("warning args = %v, want the family %s", notice.Args, noticeRunFamily)
			}
		}
	})
	undrawn := undrawnLedgerNotice(notices, func() []string { return []string{"alpha"} })
	gateways := func() []Deps { return []Deps{{Gateway: operator}} }
	for range maxLeftAttempts - 1 {
		(&connectorHost{families: map[string]*connectorVerbs{noticeRunFamily: {family: noticeRunFamily, reminders: connectors.NewReminders(), ledger: newOperatorPostLedger(dir)}}}).withdrawLeft(context.Background(), gateways, nil, undrawn)
	}
	if warnings != 0 {
		t.Fatalf("warnings before the fifth refusal = %d, want none", warnings)
	}
	(&connectorHost{families: map[string]*connectorVerbs{noticeRunFamily: {family: noticeRunFamily, reminders: connectors.NewReminders(), ledger: newOperatorPostLedger(dir)}}}).withdrawLeft(context.Background(), gateways, nil, undrawn)
	if warnings != 1 {
		t.Fatalf("warnings at the fifth refusal = %d, want exactly one", warnings)
	}
	(&connectorHost{families: map[string]*connectorVerbs{noticeRunFamily: {family: noticeRunFamily, reminders: connectors.NewReminders(), ledger: newOperatorPostLedger(dir)}}}).withdrawLeft(context.Background(), gateways, nil, undrawn)
	if warnings != 1 {
		t.Fatalf("warnings after the record was dropped = %d, want still one", warnings)
	}
}
