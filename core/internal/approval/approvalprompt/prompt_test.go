package approvalprompt_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalprompt"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
)

const session = "alpha"

type menuRoom struct {
	gateway.Gateway

	announced []contracts.Event
	menus     []string
}

func (r *menuRoom) Emit(event contracts.Event) { r.announced = append(r.announced, event) }

func (r *menuRoom) Manifest() contracts.Manifest {
	return contracts.Manifest{Capabilities: contracts.Capabilities{SelectMenus: true}}
}

func (r *menuRoom) Menu(_ context.Context, _ contracts.Conversation, _ contracts.MessageID, prompt string, _ []contracts.Choice) error {
	r.menus = append(r.menus, prompt)
	return nil
}

type routedRoom struct {
	menuRoom

	conversations []string
}

func (r *routedRoom) EmitTo(conversation contracts.Conversation, event contracts.Event) {
	r.conversations = append(r.conversations, conversation.ID)
	r.announced = append(r.announced, event)
}

type router struct {
	failure error
	asked   []string
}

func (r *router) RouteMenu(_ context.Context, channel, _, prompt, session string, _ []contracts.Choice) (contracts.MessageID, error) {
	r.asked = append(r.asked, channel+" "+session+" "+prompt)
	return "", r.failure
}

func prompterOver(published *[]contracts.Event, rooms ...approvalprompt.Room) *approvalprompt.Prompter {
	return approvalprompt.New(approvalprompt.Needs{
		Session: session,
		Rooms:   func() []approvalprompt.Room { return rooms },
		Publish: func(event contracts.Event) { *published = append(*published, event) },
		Text: func(key clitext.Key, params clitext.Params) string {
			return clitext.NewMessages().Line(i18n.English, key, params)
		},
	})
}

func question() approvalprompt.Question {
	return approvalprompt.Question{Announced: []contracts.Event{{Body: contracts.ApprovalEvent{ID: "asked"}}}, Prompt: "allow?", Hint: " (how)"}
}

func TestAQuestionIsPutWhereItCanBeAnswered(t *testing.T) {
	place := contracts.Conversation{ID: "room"}
	tests := []struct {
		name         string
		conversation contracts.Conversation
		router       *router
		wantRouted   []string
		wantWritten  []string
	}{
		{name: "as a menu where the room routes one", conversation: place, router: &router{}, wantRouted: []string{"room alpha allow?"}},
		{name: "in writing where the menu is refused", conversation: place, router: &router{failure: errors.New("no menu")}, wantRouted: []string{"room alpha allow?"}, wantWritten: []string{"allow? (how)"}},
		{name: "in writing where the place is unknown", router: &router{}, wantWritten: []string{"allow? (how)"}},
		{name: "in writing where nothing routes menus", conversation: place, wantWritten: []string{"allow? (how)"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var published []contracts.Event
			chatGateway := &menuRoom{}
			room := approvalprompt.Room{Conversation: tt.conversation, Gateway: chatGateway}
			if tt.router != nil {
				room.Menus = tt.router
			}

			prompterOver(&published, room).Ask(t.Context(), question())

			if tt.router != nil && !slices.Equal(tt.router.asked, tt.wantRouted) {
				t.Fatalf("routed = %q, want %q", tt.router.asked, tt.wantRouted)
			}
			if !slices.Equal(chatGateway.menus, tt.wantWritten) {
				t.Fatalf("written = %q, want %q", chatGateway.menus, tt.wantWritten)
			}
			if len(chatGateway.announced) != 1 || len(published) != 0 {
				t.Fatalf("announced %+v and published %+v, want one announcement in the room only", chatGateway.announced, published)
			}
		})
	}
}

func TestARoomWithoutGatewayIsOnlyAskedByMenu(t *testing.T) {
	var published []contracts.Event
	refusing := &router{failure: errors.New("no menu")}

	prompterOver(&published, approvalprompt.Room{Conversation: contracts.Conversation{ID: "room"}, Menus: refusing}).Ask(t.Context(), question())

	if len(refusing.asked) != 1 {
		t.Fatalf("routed = %q, want one menu tried", refusing.asked)
	}
}

func TestAnAnnouncementGoesToTheConversationOfARoutedGateway(t *testing.T) {
	var published []contracts.Event
	chatGateway := &routedRoom{}

	prompterOver(&published, approvalprompt.Room{Conversation: contracts.Conversation{ID: "room"}, Gateway: chatGateway}).Ask(t.Context(), question())

	if !slices.Equal(chatGateway.conversations, []string{"room"}) || len(chatGateway.announced) != 1 {
		t.Fatalf("announced %+v to %q, want once to the room", chatGateway.announced, chatGateway.conversations)
	}
}

func TestAnApprovalReachesTheStreamMaskedAndEveryRoomInFull(t *testing.T) {
	var published []contracts.Event
	first, second := &menuRoom{}, &menuRoom{}
	asked := approvalview.Asked{
		ID:       "id1",
		Request:  approval.Request{Tool: approval.VerbTool, Subject: "env set --value hunter2", Shown: "env set --value …"},
		Deadline: time.Now().Add(time.Minute),
	}

	prompterOver(&published, approvalprompt.Room{Gateway: first}, approvalprompt.Room{Gateway: second}).AskApproval(t.Context(), asked)

	requireSame(t, "stream", published, asked.StreamEvents())
	requireSame(t, "first room", first.announced, asked.AnswererEvents())
	requireSame(t, "second room", second.announced, asked.AnswererEvents())
	want := "allow " + approvalview.Describe(asked.Request) + "? (answer with `approve allow|deny id1`, see `approve allow --help`)"
	if !slices.Equal(first.menus, []string{want}) || !slices.Equal(second.menus, first.menus) {
		t.Fatalf("rooms were asked %q and %q, want %q", first.menus, second.menus, want)
	}
}

func requireSame(t *testing.T, who string, got, want []contracts.Event) {
	t.Helper()
	if !slices.EqualFunc(got, want, func(a, b contracts.Event) bool { return a.Body == b.Body }) {
		t.Fatalf("%s got %+v, want %+v", who, got, want)
	}
}
