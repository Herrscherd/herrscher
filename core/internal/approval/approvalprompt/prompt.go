// Package approvalprompt puts a question to the people who may answer it, in every room they read.
package approvalprompt

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const (
	answerCommand     = "approve allow|deny "
	answerCommandHelp = "approve allow --help"
)

// Room is a place where the question may be answered. Gateway is nil in a room that only has menus, and
// Menus is nil in a room that cannot route one.
type Room struct {
	Conversation contracts.Conversation
	Gateway      gateway.Gateway
	Menus        gateway.MenuRouter
}

// Needs is what a prompter relies on. Publish hands an event to those who follow the session without
// being in a room, and Text words a line in the language of the session.
type Needs struct {
	Session string
	Rooms   func() []Room
	Publish func(event contracts.Event)
	Text    func(key clitext.Key, params clitext.Params) string
}

// Question is what a room is asked. Hint follows Prompt where the choices cannot be shown as a menu.
type Question struct {
	Announced []contracts.Event
	Prompt    string
	Hint      string
	Choices   []contracts.Choice
}

// Prompter asks the questions of one session.
type Prompter struct {
	needs Needs
}

// New returns a prompter that has asked nothing.
func New(needs Needs) *Prompter {
	return &Prompter{needs: needs}
}

// AskApproval publishes a request that waits for an answer, then puts it to every room.
func (p *Prompter) AskApproval(ctx context.Context, asked approvalview.Asked) {
	p.Publish(asked.StreamEvents()...)
	p.Ask(ctx, Question{
		Announced: asked.AnswererEvents(),
		Prompt:    p.needs.Text(clitext.ApprovalPrompt, clitext.Params{clitext.ParamRequest: approvalview.Describe(asked.Request)}),
		Hint:      p.needs.Text(clitext.ApprovalHint, clitext.Params{clitext.ParamCommand: answerCommand + asked.ID, "Help": answerCommandHelp}),
		Choices:   approvalview.Choices(asked.ID, asked.Request),
	})
}

// Ask puts question to every room.
func (p *Prompter) Ask(ctx context.Context, question Question) {
	for _, room := range p.needs.Rooms() {
		p.askIn(ctx, room, &question)
	}
}

// Publish hands events to those who follow the session without being in a room.
func (p *Prompter) Publish(events ...contracts.Event) {
	for index := range events {
		p.needs.Publish(events[index])
	}
}

func (p *Prompter) askIn(ctx context.Context, room Room, question *Question) {
	for index := range question.Announced {
		announce(room, question.Announced[index])
	}
	if room.Menus != nil && room.Conversation.ID != "" {
		if _, err := room.Menus.RouteMenu(ctx, room.Conversation.ID, "", question.Prompt, p.needs.Session, question.Choices); err == nil {
			return
		}
	}
	if room.Gateway == nil {
		return
	}
	obs.LogCleanup(gateway.Degrade(room.Gateway).Menu(ctx, room.Conversation, "", question.Prompt+question.Hint, question.Choices))
}

func announce(room Room, event contracts.Event) {
	switch sink := room.Gateway.(type) {
	case gateway.RoutedEventSink:
		sink.EmitTo(room.Conversation, event)
	case gateway.EventSink:
		sink.Emit(event)
	}
}
