// Package home decides where the conversation of a session lives: under which home it opens, through which gateway it is announced, and what is left when it closes.
package home

import (
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	// Category is the type of a chat category, which holds new conversations.
	Category = "category"
	// Forum is the type of a forum channel, which holds new posts.
	Forum = "forum"
	// Terminal is the type of the terminal, the place sessions run with no chat platform.
	Terminal = "terminal"
)

// TerminalPrefix starts the id of every conversation of the terminal.
const TerminalPrefix = Terminal + "/"

// Ref points at the place that holds the conversations of the sessions.
type Ref struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

// TerminalRef is the home every daemon has when no chat home is configured.
func TerminalRef() Ref {
	return Ref{ID: Terminal, Type: Terminal}
}

// ServedBy returns the running gateway that opens conversations under the home, and false when none does.
func ServedBy(running []contracts.GatewaySet, under Ref) (contracts.GatewaySet, bool) {
	if !KindOf(under.Type).HasChatGateway() {
		return contracts.GatewaySet{}, false
	}
	for index := range running {
		if running[index].Admin != nil && running[index].Gateway != nil {
			return running[index], true
		}
	}
	return contracts.GatewaySet{}, false
}

// Kinds lists every type of home, in the order a message names them.
func Kinds() []string {
	return []string{Category, Forum, Terminal}
}

// KindsAnOperatorMaySet lists the types of home an operator may set, in the order a message names them.
func KindsAnOperatorMaySet() []string {
	return slices.DeleteFunc(Kinds(), func(kind string) bool { return !KindOf(kind).CanBeHome() })
}

// Kind declares what a kind of home can do. Behaviour reads these properties, never the name of the kind.
type Kind struct {
	chatGateway   bool
	channelsUnder bool
	forumPosts    bool
	canBeHome     bool
}

// KindOf returns the declaration of a home type. A type it does not declare has every capability off.
func KindOf(homeType string) Kind {
	switch homeType {
	case Category:
		return Kind{chatGateway: true, channelsUnder: true, canBeHome: true}
	case Forum:
		return Kind{chatGateway: true, forumPosts: true, canBeHome: true}
	case Terminal:
		return Kind{channelsUnder: true}
	}
	return Kind{}
}

// HasChatGateway reports whether a chat gateway serves the home.
func (k Kind) HasChatGateway() bool { return k.chatGateway }

// OpensChannels reports whether sessions open their channels under the home.
func (k Kind) OpensChannels() bool { return k.channelsUnder }

// PostsToForum reports whether sessions open their conversations as posts of the home.
func (k Kind) PostsToForum() bool { return k.forumPosts }

// CanBeHome reports whether an operator may set a conversation of this type as the home.
func (k Kind) CanBeHome() bool { return k.canBeHome }
