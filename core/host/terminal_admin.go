package host

import (
	"context"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

type terminalChannelAdmin struct {
	seq *atomic.Int64
}

func newTerminalChannelAdmin() terminalChannelAdmin {
	return terminalChannelAdmin{seq: &atomic.Int64{}}
}

func (terminalChannelAdmin) Kind(context.Context, string) (string, error) {
	return home.TextType, nil
}

func (a terminalChannelAdmin) CreateUnder(_ context.Context, _, name string) (string, error) {
	return home.TerminalPrefix + terminalSlug(name) + "-" + strconv.FormatInt(a.seq.Add(1), 10), nil
}

func (a terminalChannelAdmin) ForumPost(ctx context.Context, parentID, name, _ string) (string, error) {
	return a.CreateUnder(ctx, parentID, name)
}

func (terminalChannelAdmin) Archive(context.Context, string) error {
	return nil
}

func (terminalChannelAdmin) Send(context.Context, string, string) error {
	return nil
}

func (terminalChannelAdmin) ChannelRef(channelID string) string {
	return channelID
}

func terminalSlug(text string) string {
	var builder strings.Builder
	for _, char := range strings.ToLower(text) {
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9', char == '-', char == '_':
			builder.WriteRune(char)
		default:
			builder.WriteRune('-')
		}
	}
	out := strings.Trim(builder.String(), "-")
	if out == "" {
		return kindSession
	}
	return out
}
