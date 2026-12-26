package state

import "slices"

// HomeCategory is the home type of a chat category, which holds new conversations.
const HomeCategory = "category"

// HomeForum is the home type of a forum channel, which holds new posts.
const HomeForum = "forum"

// HomeTerminal is the home type of the terminal, the place sessions run with no chat platform.
const HomeTerminal = "terminal"

// TerminalHome is the home every state has when no chat home is configured.
func TerminalHome() HomeRef {
	return HomeRef{ID: HomeTerminal, Type: HomeTerminal}
}

// HomeKinds lists every home type the state declares, in the order a message names them.
func HomeKinds() []string {
	return []string{HomeCategory, HomeForum, HomeTerminal}
}

// HomeKindsAnOperatorMaySet lists the home types an operator may set, in the order a message names them.
func HomeKindsAnOperatorMaySet() []string {
	return slices.DeleteFunc(HomeKinds(), func(kind string) bool { return !KindOfHome(kind).CanBeHome() })
}

// HomeKind declares what a kind of home can do. Behaviour reads these properties, never the name of the kind.
type HomeKind struct {
	chatGateway   bool
	channelsUnder bool
	forumPosts    bool
	canBeHome     bool
}

// KindOfHome returns the declaration of a home type. A type it does not declare has every capability off.
func KindOfHome(homeType string) HomeKind {
	switch homeType {
	case HomeCategory:
		return HomeKind{chatGateway: true, channelsUnder: true, canBeHome: true}
	case HomeForum:
		return HomeKind{chatGateway: true, forumPosts: true, canBeHome: true}
	case HomeTerminal:
		return HomeKind{channelsUnder: true}
	}
	return HomeKind{}
}

// HasChatGateway reports whether a chat gateway serves the home.
func (k HomeKind) HasChatGateway() bool { return k.chatGateway }

// OpensChannels reports whether sessions open their channels under the home.
func (k HomeKind) OpensChannels() bool { return k.channelsUnder }

// PostsToForum reports whether sessions open their conversations as posts of the home.
func (k HomeKind) PostsToForum() bool { return k.forumPosts }

// CanBeHome reports whether an operator may set a conversation of this type as the home.
func (k HomeKind) CanBeHome() bool { return k.canBeHome }
