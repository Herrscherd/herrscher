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
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestASessionMessageStartingWithAnAtNameIsSplitIntoTheNameAndTheMessage(t *testing.T) {
	handle, rest, ok := splitMention("  @reviewer relis le diff  ")
	if !ok || handle != "reviewer" || rest != "relis le diff" {
		t.Fatalf("splitMention = %q %q %v, want reviewer, relis le diff, true", handle, rest, ok)
	}
}

func TestAnAtNameInsideOrAloneInAMessageIsNotAMention(t *testing.T) {
	for _, text := range []string{"relis @reviewer", "bonjour @reviewer et toi", "@ relis", "@", "", "@,  relis"} {
		if _, _, ok := splitMention(text); ok {
			t.Fatalf("splitMention(%q) routed a message that is not addressed to a child", text)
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

func TestTheSendArgumentsKeepTheirAttachmentsAndAuthorAndSwapOnlyTheTargetAndText(t *testing.T) {
	args := []string{"session", "send", "--name", "lead", "--text", "@reviewer relis", "--attachments", "a.png", "--author", "shan"}
	routed, ok := withSendTarget(args, "worker", "relis")
	want := []string{"session", "send", "--name", "worker", "--text", "relis", "--attachments", "a.png", "--author", "shan"}
	if !ok || !slices.Equal(routed, want) {
		t.Fatalf("withSendTarget = %v %v, want %v", routed, ok, want)
	}
	if !slices.Equal(args[2:5], []string{"--name", "lead", "--text"}) {
		t.Fatal("withSendTarget modified the caller's arguments")
	}
	if _, ok := withSendTarget([]string{"session", "send", "--name", "lead"}, "worker", "relis"); ok {
		t.Fatal("withSendTarget routed a send without a text flag")
	}
}

type recordedSend struct {
	name string
	text string
}

func mentionHub(t *testing.T, st *state.State, sent *[]recordedSend) *hub {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	cmd := mustCmd(contracts.New(nsSession, "send").
		ValueParam(paramName, "session name", true).
		ValueParam("text", "text", true).
		ValueParam("attachments", "attachments", false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			*sent = append(*sent, recordedSend{name: in.Get(paramName), text: in.Get("text")})
			return contracts.Result{}, nil
		}))
	if err := reg.Add(cmd); err != nil {
		t.Fatal(err)
	}
	return authzHubOver(t, st, reg)
}

func mentionState(t *testing.T, extra ...state.Session) *state.State {
	t.Helper()
	sessions := []state.Session{
		{Name: "lead", Agent: "codeur"},
		{Name: "worker", Parent: "lead", Agent: "reviewer"},
	}
	return authzState(t, append(sessions, extra...), map[string]string{"chat:1": "member"})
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
	ctx := withSessionPrincipal(context.Background(), "lead")
	if _, err := h.Dispatch(ctx, humanSend("@reviewer relis")); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0] != (recordedSend{name: "lead", text: "@reviewer relis"}) {
		t.Fatalf("an agent's message sent %v, want it kept whole for lead", sent)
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

func TestAnAtNameAcceptsAFinalCommaOrColonGluedToTheName(t *testing.T) {
	for text, want := range map[string]string{
		"@reviewer, relis le diff": "relis le diff",
		"@reviewer: relis le diff": "relis le diff",
		"@reviewer":                "",
	} {
		handle, rest, ok := splitMention(text)
		if !ok || handle != "reviewer" || rest != want {
			t.Fatalf("splitMention(%q) = %q %q %v, want reviewer, %q, true", text, handle, rest, ok, want)
		}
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

func TestAnAtNameAimsOnlyAtTheChildrenTheSenderMayWriteTo(t *testing.T) {
	var sent []recordedSend
	st := peopleState(t, "person-chat:1", "person-chat:1", state.Session{Name: "other", Parent: "lead", Agent: "reviewer", Person: "bob"})
	h := mentionHub(t, st, &sent)
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	if _, err := h.Dispatch(ctx, humanSend("@reviewer relis")); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0].name != "worker" {
		t.Fatalf("sent = %v, want the message to worker, the only child the sender may write to", sent)
	}
}

func TestASenderWhoMayWriteTheParentButNotTheChildIsRefusedWithoutFallback(t *testing.T) {
	var sent []recordedSend
	st := peopleState(t, "person-chat:1", "bob")
	h := mentionHub(t, st, &sent)
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	_, err := h.Dispatch(ctx, humanSend("@reviewer relis"))
	if err == nil {
		t.Fatal("a sender without the right on the child must be refused")
	}
	if len(sent) != 0 {
		t.Fatalf("a sender without the right on the child sent %v, the parent must not receive it either", sent)
	}
}

func TestASenderWhoMayWriteTheChildButNotTheParentReachesTheChild(t *testing.T) {
	var sent []recordedSend
	st := peopleState(t, "bob", "person-chat:1")
	h := mentionHub(t, st, &sent)
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	if _, err := h.Dispatch(ctx, humanSend("@reviewer relis")); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0] != (recordedSend{name: "worker", text: "relis"}) {
		t.Fatalf("sent = %v, want the message to worker only", sent)
	}
}

func TestAnUnwritableChildIsNotRevealedToASenderWhoCannotListSessions(t *testing.T) {
	var sent []recordedSend
	st := peopleState(t, "person-chat:1", "bob")
	h := mentionHub(t, st, &sent)
	ctx := contracts.WithPrincipal(context.Background(), "chat:9")
	_, err := h.Dispatch(ctx, humanSend("@reviewer relis"))
	if err != nil && strings.Contains(err.Error(), "worker") {
		t.Fatalf("refusal %q reveals a child the sender cannot see", err)
	}
	if len(sent) != 0 {
		t.Fatalf("sent %v to a sender without any right", sent)
	}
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
	table := newSessionTable(newHostMessages(), clitext.NewMessages(), fixedLanguageSource(i18n.English), nil)
	table.routes = h.routeMention
	lead := newSessionDriver(newHostMessages(), clitext.NewMessages(), "lead", nil, nil, nil, io.Discard)
	worker := newSessionDriver(newHostMessages(), clitext.NewMessages(), "worker", nil, nil, nil, io.Discard)
	lead.sessions, worker.sessions = table, table
	table.register("lead", lead)
	table.register("worker", worker)
	h.sessions = table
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

func peopleState(t *testing.T, leadPerson, workerPerson string, extra ...state.Session) *state.State {
	t.Helper()
	sessions := []state.Session{
		{Name: "lead", Agent: "codeur", Person: leadPerson},
		{Name: "worker", Parent: "lead", Agent: "reviewer", Person: workerPerson},
	}
	st := authzState(t, append(sessions, extra...), map[string]string{"chat:1": "member"})
	if err := st.AddPerson(state.Person{ID: "bob"}); err != nil {
		t.Fatal(err)
	}
	return st
}
