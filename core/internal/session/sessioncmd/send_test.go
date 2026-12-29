package sessioncmd

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
)

type submission struct {
	name    string
	inbound gateway.Inbound
	sent    exchange.Exchange
}

type outlet struct {
	received []submission
}

func (m *outlet) needs() SendNeeds {
	return SendNeeds{
		Messages:    clitext.NewMessages(),
		Limit:       time.Minute,
		RunsGateway: func(kind string) bool { return kind == "wireless" },
		Submit: func(_ context.Context, name string, inbound gateway.Inbound, sent exchange.Exchange) error {
			m.received = append(m.received, submission{name: name, inbound: inbound, sent: sent})
			return nil
		},
	}
}

func (m *outlet) only(t *testing.T) submission {
	t.Helper()
	if len(m.received) != 1 {
		t.Fatalf("%d messages submitted, want 1", len(m.received))
	}
	return m.received[0]
}

func (m *outlet) send(ctx context.Context, params ...string) error {
	return m.needs().send(ctx, args(params...))
}

func TestTheOperatorWritesToASessionAsThemselves(t *testing.T) {
	box := &outlet{}
	_, err := run(t, func(_ *clitext.Messages, name func(string) command.Name) command.LeafNode {
		return Send(name, box.needs())
	}, i18n.English, "send", "--name", "alpha", "--text", "bonjour", "--attachments", `["/tmp/plan.pdf"]`)
	if err != nil {
		t.Fatal(err)
	}
	got := box.only(t)
	if got.name != "alpha" || got.inbound.Text != "bonjour" || got.inbound.Author != "you" || got.inbound.AuthorID != authz.LocalPersonID || got.sent != (exchange.Exchange{}) {
		t.Fatalf("submitted %+v, want the message of the operator", got)
	}
	if len(got.inbound.Attachments) != 1 || got.inbound.Attachments[0].Filename != "plan.pdf" {
		t.Fatalf("attachments = %+v, want plan.pdf", got.inbound.Attachments)
	}
}

func TestAMessageKeepsTheAuthorTheOperatorNames(t *testing.T) {
	box := &outlet{}
	if err := box.send(authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal}), "name", "alpha", "text", "bonjour", "author", "leo"); err != nil {
		t.Fatal(err)
	}
	if got := box.only(t); got.inbound.Author != "leo" {
		t.Fatalf("author = %q, want leo", got.inbound.Author)
	}
}

func TestAMessageWrittenByASessionCarriesItsExchange(t *testing.T) {
	box := &outlet{}
	ctx := authz.WithPrincipal(t.Context(), authz.SessionPrincipal("lead"))
	if err := box.send(ctx, "name", "alpha", "text", "corrige", "author", "leo"); err != nil {
		t.Fatal(err)
	}
	got := box.only(t)
	if got.inbound.Author != "lead" || got.sent != (exchange.Exchange{From: "lead", Genre: exchange.Message}) {
		t.Fatalf("submitted %+v, want the message of lead whatever author it names", got)
	}
}

func TestOnlyTheOperatorNamesTheGatewayOfAMessage(t *testing.T) {
	box := &outlet{}
	ctx := authz.WithPrincipal(t.Context(), authz.SessionPrincipal("alpha"))
	if err := box.send(ctx, "name", "alpha", "text", "hi", "origin", "wireless"); !errors.Is(err, ErrOriginForged) {
		t.Fatalf("a session naming the gateway of a message: error = %v, want ErrOriginForged", err)
	}
	if len(box.received) != 0 {
		t.Fatalf("submitted %+v, want nothing", box.received)
	}
	if err := box.send(authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal}), "name", "alpha", "text", "hi", "origin", "wireless"); err != nil {
		t.Fatal(err)
	}
	if got := box.only(t); got.inbound.Conversation.Gateway != "wireless" {
		t.Fatalf("origin = %q, want wireless", got.inbound.Conversation.Gateway)
	}
}

func TestTheOriginOfAMessageIsTheTerminalOrARunningGateway(t *testing.T) {
	for _, known := range []string{"terminal", "wireless"} {
		if err := new(outlet).send(authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal}), "name", "alpha", "text", "hi", "origin", known); err != nil {
			t.Fatalf("origin %q: %v", known, err)
		}
	}
	for _, unknown := range []string{"radio", "Wireless", "wireless "} {
		if err := new(outlet).send(authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal}), "name", "alpha", "text", "hi", "origin", unknown); !errors.Is(err, ErrOriginUnknown) {
			t.Fatalf("origin %q: error = %v, want ErrOriginUnknown", unknown, err)
		}
	}
}

func TestThePathsOfTheAttachmentsMayHoldAnyCharacter(t *testing.T) {
	files, err := attachmentsOf(clitext.NewMessages(), `["/tmp/a b#c?.png","/tmp/plain.pdf"]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("got %d attachments, want 2", len(files))
	}
	if files[0].URL != "file:///tmp/a%20b%23c%3F.png" || files[0].Filename != "a b#c?.png" {
		t.Fatalf("attachment = %+v, want its path escaped and its name as it is", files[0])
	}
}

func TestAttachmentsAreAListInJSON(t *testing.T) {
	if _, err := attachmentsOf(clitext.NewMessages(), "/tmp/a.png,/tmp/b.png"); err == nil {
		t.Fatal("a bare comma list must be refused, not silently read as one path")
	}
	if files, err := attachmentsOf(clitext.NewMessages(), ""); err != nil || files != nil {
		t.Fatalf("empty = %v, %v; want no attachments and no error", files, err)
	}
}

func TestAFlagLeftWithoutAValueDoesNotSwallowTheNextFlag(t *testing.T) {
	routed := RedirectSend([]string{"session", "send", "--name", "--attachments", "a.png", "--text=@reviewer relis"}, "worker", "relis")
	want := []string{"session", "send", "--attachments", "a.png", "--name=worker", "--text=relis"}
	if !slices.Equal(routed, want) {
		t.Fatalf("RedirectSend = %v, want %v", routed, want)
	}
}

func TestARedirectedMessageKeepsItsAttachmentsAndAuthorAndSwapsOnlyTheTargetAndText(t *testing.T) {
	asked := []string{"session", "send", "--name", "lead", "--text", "@reviewer relis", "--attachments", "a.png", "--author", "shan"}
	routed := RedirectSend(asked, "worker", "relis")
	want := []string{"session", "send", "--attachments", "a.png", "--author", "shan", "--name=worker", "--text=relis"}
	if !slices.Equal(routed, want) {
		t.Fatalf("RedirectSend = %v, want %v", routed, want)
	}
	if !slices.Equal(asked[2:5], []string{"--name", "lead", "--text"}) {
		t.Fatal("RedirectSend modified the caller's arguments")
	}
	if got, want := SendArgs("worker", "--name=lead"), []string{"session", "send", "--name=worker", "--text=--name=lead"}; !slices.Equal(got, want) {
		t.Fatalf("SendArgs = %v, want %v", got, want)
	}
}
