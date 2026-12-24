package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestProxyRefusesEveryChannelOnWindows(t *testing.T) {
	for _, channel := range []ProxyChannel{ProxyCommand, ProxyEvents} {
		err := RunProxy(context.Background(), clitext.NewMessages(), RuntimeLayout{}, "", "", channel, strings.NewReader(""), io.Discard)
		if !errors.Is(err, errProxyUnsupportedPlatform) {
			t.Fatalf("%s: RunProxy error = %v, want errProxyUnsupportedPlatform", channel, err)
		}
	}
}
