package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestProxyRefusesEveryChannelOnWindows(t *testing.T) {
	for _, channel := range []ProxyChannel{ProxyCommand, ProxyEvents} {
		err := RunProxy(context.Background(), RuntimeLayout{}, "", "", channel, strings.NewReader(""), io.Discard)
		if !errors.Is(err, errProxyUnsupportedPlatform) {
			t.Fatalf("%s: RunProxy error = %v, want errProxyUnsupportedPlatform", channel, err)
		}
	}
}
