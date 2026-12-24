package host

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestASessionMessageStartingWithAnAtNameIsSplitIntoTheNameAndTheMessage(t *testing.T) {
	candidates := mentionCandidates("  @reviewer relis le diff  ")
	if len(candidates) != 1 || candidates[0].handle != "reviewer" || candidates[0].rest != "relis le diff" {
		t.Fatalf("mentionCandidates = %+v, want one candidate reviewer, relis le diff", candidates)
	}
}

func TestAnAtNameInsideOrAloneInAMessageIsNotAMention(t *testing.T) {
	for _, text := range []string{"relis @reviewer", "bonjour @reviewer et toi", "@ relis", "@", "", "a@b.com relis"} {
		if candidates := mentionCandidates(text); len(candidates) != 0 {
			t.Fatalf("mentionCandidates(%q) = %+v, want no candidate", text, candidates)
		}
	}
}

func TestAnAtNameMatchesOnlyALiveChildOfTheCurrentSession(t *testing.T) {
	sessions := []state.Session{
		{Name: "lead"},
		{Name: "worker", Parent: "lead", Agent: "reviewer"},
		{Name: "archived", Parent: "lead", Agent: "archivist", Archived: true},
		{Name: "stranger", Agent: "reviewer"},
	}
	if got := mentionMatches(sessions, "lead", "worker"); !slices.Equal(got, []string{"worker"}) {
		t.Fatalf("session name matched %v, want [worker]", got)
	}
	if got := mentionMatches(sessions, "lead", "reviewer"); !slices.Equal(got, []string{"worker"}) {
		t.Fatalf("agent name matched %v, want [worker] and not the stranger", got)
	}
	if got := mentionMatches(sessions, "lead", "archivist"); len(got) != 0 {
		t.Fatalf("an archived child matched %v", got)
	}
	if got := mentionMatches(sessions, "lead", "stranger"); len(got) != 0 {
		t.Fatalf("a session that is not a child matched %v", got)
	}
}

func TestTwoChildrenNamedTheSameAreAmbiguous(t *testing.T) {
	sessions := []state.Session{
		{Name: "lead"},
		{Name: "alpha", Parent: "lead", Agent: "reviewer"},
		{Name: "reviewer", Parent: "lead", Agent: "builder"},
	}
	if got := mentionMatches(sessions, "lead", "reviewer"); !slices.Equal(got, []string{"alpha", "reviewer"}) {
		t.Fatalf("matches = %v, want both children listed", got)
	}
}

func TestAFlagLeftWithoutAValueDoesNotSwallowTheNextFlag(t *testing.T) {
	routed := withSendTarget([]string{"session", "send", "--name", "--attachments", "a.png", "--text=@reviewer relis"}, "worker", "relis")
	want := []string{"session", "send", "--attachments", "a.png", "--name=worker", "--text=relis"}
	if !slices.Equal(routed, want) {
		t.Fatalf("withSendTarget = %v, want %v", routed, want)
	}
}

func TestTheSendArgumentsKeepTheirAttachmentsAndAuthorAndSwapOnlyTheTargetAndText(t *testing.T) {
	args := []string{"session", "send", "--name", "lead", "--text", "@reviewer relis", "--attachments", "a.png", "--author", "shan"}
	routed := withSendTarget(args, "worker", "relis")
	want := []string{"session", "send", "--attachments", "a.png", "--author", "shan", "--name=worker", "--text=relis"}
	if !slices.Equal(routed, want) {
		t.Fatalf("withSendTarget = %v, want %v", routed, want)
	}
	if !slices.Equal(args[2:5], []string{"--name", "lead", "--text"}) {
		t.Fatal("withSendTarget modified the caller's arguments")
	}
}

type recordedSend struct {
	name string
	text string
}

func mentionHub(t *testing.T, st *state.State, sent *[]recordedSend) *hub {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	mountTestLeaf(t, reg, func(name func(string) contracts.Name) contracts.LeafNode {
		return sessionSendLeafRunning(name, func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			*sent = append(*sent, recordedSend{name: in.Get(paramName), text: in.Get("text")})
			return contracts.Result{}, nil
		})
	})
	return authzHubOver(t, st, reg)
}

func mentionState(t *testing.T, extra ...state.Session) *state.State {
	t.Helper()
	sessions := []state.Session{
		{Name: "lead", Agent: "codeur"},
		{Name: "worker", Parent: "lead", Agent: "reviewer"},
	}
	return authzState(t, append(sessions, extra...), map[string]string{"chat:1": "operator"})
}

func humanSend(text string) []string {
	return []string{nsSession, "send", "--name", "lead", "--text", text}
}

func TestAHumanMessageAddressedToAChildReachesThatChildAndTheParentNeverSeesIt(t *testing.T) {
	var sent []recordedSend
	h := mentionHub(t, mentionState(t), &sent)
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	res, err := h.Dispatch(ctx, humanSend("@reviewer relis le diff"))
	if err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0] != (recordedSend{name: "worker", text: "relis le diff"}) {
		t.Fatalf("sent = %v, want one message to worker with the text after the name", sent)
	}
	ack, rendered := res.Rendered()
	if !rendered || !strings.Contains(ack, "worker") {
		t.Fatalf("the sender's acknowledgement %q does not say where the message went", ack)
	}
}

func TestAMessageWithoutAKnownChildStaysWithTheParent(t *testing.T) {
	for _, text := range []string{"@nobody relis", "relis @reviewer", "@lead relis", "worker relis"} {
		var sent []recordedSend
		h := mentionHub(t, mentionState(t), &sent)
		ctx := contracts.WithPrincipal(context.Background(), "chat:1")
		if _, err := h.Dispatch(ctx, humanSend(text)); err != nil {
			t.Fatal(err)
		}
		if len(sent) != 1 || sent[0] != (recordedSend{name: "lead", text: text}) {
			t.Fatalf("%q sent %v, want the message unchanged to lead", text, sent)
		}
	}
}

func TestAnAmbiguousAtNameSendsNothingAndNamesBothChildren(t *testing.T) {
	var sent []recordedSend
	st := mentionState(t, state.Session{Name: "other", Parent: "lead", Agent: "reviewer"})
	h := mentionHub(t, st, &sent)
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	_, err := h.Dispatch(ctx, humanSend("@reviewer relis"))
	if err == nil {
		t.Fatal("an ambiguous @name must be refused")
	}
	if len(sent) != 0 {
		t.Fatalf("an ambiguous @name sent %v", sent)
	}
	if !strings.Contains(err.Error(), "worker") || !strings.Contains(err.Error(), "other") {
		t.Fatalf("refusal %q must list both child names", err)
	}
}

func TestAnAgentMessageIsNeverRoutedByAnAtName(t *testing.T) {
	var sent []recordedSend
	h := mentionHub(t, mentionState(t), &sent)
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead"))
	if _, err := h.Dispatch(ctx, humanSend("@reviewer relis")); err != nil {
		t.Fatal(err)
	}
	if want := []recordedSend{{name: "lead", text: "@reviewer relis"}}; !slices.Equal(sent, want) {
		t.Fatalf("an agent's session send reached %v, want %v", sent, want)
	}
}

func TestAMessageRoutedToAChildNeedsTheSameRightAsWritingToItDirectly(t *testing.T) {
	var sent []recordedSend
	h := mentionHub(t, mentionState(t), &sent)
	ctx := contracts.WithPrincipal(context.Background(), "chat:9")
	if _, err := h.st.SetRole("chat:9", "viewer", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Dispatch(ctx, humanSend("@reviewer relis")); err == nil {
		t.Fatal("a viewer must not reach a child by an @name")
	}
	if len(sent) != 0 {
		t.Fatalf("a refused viewer still sent %v", sent)
	}
}

func TestAnAtNameAcceptsPunctuationGluedToTheName(t *testing.T) {
	for text, want := range map[string]string{
		"@reviewer, relis le diff":  "relis le diff",
		"@reviewer: relis le diff":  "relis le diff",
		"@reviewer,relis le diff":   "relis le diff",
		"@reviewer:relis le diff":   "relis le diff",
		"@reviewer.relis le diff":   "relis le diff",
		"@reviewer,, relis le diff": ", relis le diff",
		"@reviewer":                 "",
		"@reviewer,":                "",
	} {
		var sent []recordedSend
		h := mentionHub(t, mentionState(t), &sent)
		ctx := contracts.WithPrincipal(context.Background(), "chat:1")
		if _, err := h.Dispatch(ctx, humanSend(text)); want != "" && err != nil {
			t.Fatalf("Dispatch(%q): %v", text, err)
		}
		if want == "" {
			if len(sent) != 0 {
				t.Fatalf("%q sent %v, want a refusal", text, sent)
			}
			continue
		}
		if len(sent) != 1 || sent[0].name != "worker" || sent[0].text != want {
			t.Fatalf("%q sent %v, want worker with %q", text, sent, want)
		}
	}
}

func TestAnExactNameWithPunctuationWinsOverItsPrefix(t *testing.T) {
	var sent []recordedSend
	h := mentionHub(t, mentionState(t, state.Session{Name: "rev.x", Parent: "lead", Agent: "autre"}), &sent)
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	if _, err := h.Dispatch(ctx, humanSend("@rev.x relis")); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0].name != "rev.x" || sent[0].text != "relis" {
		t.Fatalf("sent %v, want rev.x with relis", sent)
	}
}

func TestAnAtNameAloneWithoutTextOrAttachmentIsRefusedAndSendsNothing(t *testing.T) {
	var sent []recordedSend
	h := mentionHub(t, mentionState(t), &sent)
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	_, err := h.Dispatch(ctx, humanSend("@reviewer"))
	if err == nil || !strings.Contains(err.Error(), "reviewer") {
		t.Fatalf("an @name alone must be refused naming it, got %v", err)
	}
	if len(sent) != 0 {
		t.Fatalf("an @name alone sent %v", sent)
	}
}

func TestAnAtNameAloneWithAnAttachmentGoesToTheChildWithAnEmptyText(t *testing.T) {
	var sent []recordedSend
	h := mentionHub(t, mentionState(t), &sent)
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	args := append(humanSend("@reviewer"), "--attachments", "a.png")
	if _, err := h.Dispatch(ctx, args); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0] != (recordedSend{name: "worker", text: ""}) {
		t.Fatalf("sent = %v, want an empty message to worker", sent)
	}
}

func TestASenderWhoMayWriteTheChildButNotTheParentReachesTheChild(t *testing.T) {
	var sent []recordedSend
	h := mentionHub(t, peopleState(t, "bob", "person-chat:1"), &sent)
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	if _, err := h.Dispatch(ctx, humanSend("relis")); err == nil {
		t.Fatal("the sender was expected to have no right on the parent")
	}
	if _, err := h.Dispatch(ctx, humanSend("@reviewer relis")); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0] != (recordedSend{name: "worker", text: "relis"}) {
		t.Fatalf("sent = %v, want the message to worker only", sent)
	}
}

func TestASenderWhoMayWriteTheParentButNotTheChildIsRefusedWithoutFallback(t *testing.T) {
	for _, text := range []string{"@reviewer relis", "@reviewer --name=lead", "@reviewer --name lead"} {
		t.Run(text, func(t *testing.T) {
			var sent []recordedSend
			h := mentionHub(t, peopleState(t, "person-chat:1", "bob"), &sent)
			lead, worker := wireRoutedTable(t, h)
			ctx := contracts.WithPrincipal(context.Background(), "chat:1")
			if _, err := h.Dispatch(ctx, humanSend(text)); err == nil {
				t.Fatal("the dispatched message was not refused")
			}
			if err := h.Send(ctx, "lead", contracts.Inbound{Text: text}); err == nil {
				t.Fatal("the message sent by a gateway was not refused")
			}
			if len(sent) != 0 || len(queuedTexts(lead)) != 0 || len(queuedTexts(worker)) != 0 {
				t.Fatalf("a refused message was delivered: sent=%v lead=%v worker=%v", sent, queuedTexts(lead), queuedTexts(worker))
			}
		})
	}
}

func TestARoutedMessageThatLooksLikeAFlagReachesTheChildWhole(t *testing.T) {
	for _, form := range [][]string{
		{nsSession, verbSend, "--name", "lead", "--text", "@reviewer --name=lead"},
		{nsSession, verbSend, "--name=lead", "--text=@reviewer --name=lead"},
		{nsSession, verbSend, "--name", "worker", "--name", "lead", "--text", "@reviewer --name=lead"},
	} {
		var sent []recordedSend
		h := mentionHub(t, mentionState(t), &sent)
		if _, err := h.Dispatch(contracts.WithPrincipal(context.Background(), "chat:1"), form); err != nil {
			t.Fatalf("Dispatch(%q): %v", form, err)
		}
		if len(sent) != 1 || sent[0] != (recordedSend{name: "worker", text: "--name=lead"}) {
			t.Fatalf("Dispatch(%q) sent %v, want --name=lead kept as the text for worker", form, sent)
		}
	}
}

func TestAnUnwritableChildIsNotRevealedToASenderWhoCannotListSessions(t *testing.T) {
	var sent []recordedSend
	h := mentionHub(t, peopleState(t, "person-chat:1", "bob"), &sent)
	ctx := contracts.WithPrincipal(context.Background(), "chat:9")
	_, hidden := h.Dispatch(ctx, humanSend("@reviewer relis"))
	_, unknown := h.Dispatch(ctx, humanSend("@ghost relis"))
	if withoutName(hidden, "reviewer") != withoutName(unknown, "ghost") {
		t.Fatalf("an unwritable child answers %v, an unknown name answers %v: the sender learns the child exists", hidden, unknown)
	}
	if len(sent) != 0 {
		t.Fatalf("sent %v to a sender without any right", sent)
	}
}

func withoutName(err error, name string) string {
	if err == nil {
		return ""
	}
	return strings.ReplaceAll(err.Error(), name, "NAME")
}

func TestTheAcknowledgementFollowsTheCallerLanguageNotTheDaemonLanguage(t *testing.T) {
	var sent []recordedSend
	h := mentionHub(t, mentionState(t), &sent)
	ctx := clitext.WithCallerLanguage(contracts.WithPrincipal(context.Background(), "chat:1"), "fr")
	res, err := h.Dispatch(ctx, humanSend("@reviewer relis"))
	if err != nil {
		t.Fatal(err)
	}
	ack, rendered := res.Rendered()
	if !rendered || !strings.Contains(ack, "envoyé") {
		t.Fatalf("acknowledgement %q, want the French text for a French caller", ack)
	}
}

func TestASendThroughTheGatewayPathIsRoutedToTheChild(t *testing.T) {
	var sent []recordedSend
	h := mentionHub(t, mentionState(t), &sent)
	lead, worker := wireRoutedTable(t, h)
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	if err := h.Send(ctx, "lead", contracts.Inbound{Text: "@reviewer relis"}); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 0 {
		t.Fatalf("Send reached the session send command %v, want the child queue only", sent)
	}
	if got := queuedTexts(worker); len(got) != 1 || got[0] != "relis" {
		t.Fatalf("worker queue = %v, want the message without its @name", got)
	}
	if got := queuedTexts(lead); len(got) != 0 {
		t.Fatalf("the parent received %v", got)
	}
}

func wireRoutedTable(t *testing.T, h *hub) (*sessionDriver, *sessionDriver) {
	t.Helper()
	table := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), fixedLanguageSource(i18n.English), nil)
	table.routes = h.routeMention
	lead := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "lead", nil, nil, nil, io.Discard)
	worker := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "worker", nil, nil, nil, io.Discard)
	lead.sessions, worker.sessions = table, table
	table.register("lead", lead)
	table.register("worker", worker)
	h.sessions = table
	return lead, worker
}

func TestAGuestWhoMayNotSeeTheChildGetsTheSameDeliveryAsForAnUnknownName(t *testing.T) {
	hiddenLead, hiddenWorker, hiddenErr := sendAsGuest(t, "@reviewer relis")
	unknownLead, unknownWorker, unknownErr := sendAsGuest(t, "@ghost relis")
	if hiddenErr != nil || unknownErr != nil {
		t.Fatalf("Send errors: hidden child %v, unknown name %v; want none for both", hiddenErr, unknownErr)
	}
	if !slices.Equal(hiddenLead, []string{"@reviewer relis"}) || !slices.Equal(unknownLead, []string{"@ghost relis"}) {
		t.Fatalf("parent queues: hidden child %v, unknown name %v; want the message unchanged in both", hiddenLead, unknownLead)
	}
	if len(hiddenWorker) != 0 || len(unknownWorker) != 0 {
		t.Fatalf("the child received %v and %v, want nothing", hiddenWorker, unknownWorker)
	}
}

func sendAsGuest(t *testing.T, text string) ([]string, []string, error) {
	t.Helper()
	var sent []recordedSend
	h := mentionHub(t, peopleState(t, "", "bob"), &sent)
	lead, worker := wireRoutedTable(t, h)
	err := h.Send(contracts.WithPrincipal(context.Background(), "chat:9"), "lead", contracts.Inbound{Text: text})
	if len(sent) != 0 {
		t.Fatalf("a guest reached the session send command %v", sent)
	}
	return queuedTexts(lead), queuedTexts(worker), err
}

func TestAnAmbiguousAtNameIsWrittenInFrenchForAFrenchCaller(t *testing.T) {
	var sent []recordedSend
	st := mentionState(t, state.Session{Name: "worker2", Parent: "lead", Agent: "reviewer"})
	h := mentionHub(t, st, &sent)
	ctx := clitext.WithCallerLanguage(contracts.WithPrincipal(context.Background(), "chat:1"), "fr")
	_, err := h.Dispatch(ctx, humanSend("@reviewer relis"))
	if err == nil {
		t.Fatal("an ambiguous @name was not refused")
	}
	text := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), i18n.French, err).Error()
	if !strings.Contains(text, "désigne plusieurs sessions") || !strings.Contains(text, `"worker"`) {
		t.Fatalf("refusal %q, want the French text naming the matching sessions", text)
	}
	if len(sent) != 0 {
		t.Fatalf("an ambiguous @name sent %v", sent)
	}
}

func peopleState(t *testing.T, leadPerson, workerPerson string) *state.State {
	t.Helper()
	sessions := []state.Session{
		{Name: "lead", Agent: "codeur", Person: leadPerson},
		{Name: "worker", Parent: "lead", Agent: "reviewer", Person: workerPerson},
	}
	st := authzState(t, sessions, map[string]string{"chat:1": "operator"})
	if err := st.AddPerson(state.Person{ID: "bob"}); err != nil {
		t.Fatal(err)
	}
	return st
}
