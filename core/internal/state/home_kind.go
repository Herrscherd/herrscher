package state

// HomeTerminal is the home type of the terminal, the place sessions run with no chat platform.
const HomeTerminal = "terminal"

// HomeKind declares what a kind of home can do. Behaviour reads these properties, never the name of the kind.
type HomeKind struct {
	chatless      bool
	channelsUnder bool
}

var homeKinds = map[string]HomeKind{
	"category":   {channelsUnder: true},
	HomeTerminal: {chatless: true, channelsUnder: true},
}

// KindOfHome returns the declaration of a home type. A type it does not declare has every capability off.
func KindOfHome(homeType string) HomeKind {
	return homeKinds[homeType]
}

// HasChatGateway reports whether a chat gateway serves the home.
func (k HomeKind) HasChatGateway() bool { return !k.chatless }

// OpensChannels reports whether sessions open their channels under the home.
func (k HomeKind) OpensChannels() bool { return k.channelsUnder }
