package daemonproxy

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

func TestProxyRefusesEveryChannelOnWindows(t *testing.T) {
	for _, channel := range []Channel{Command, Events} {
		err := Run(t.Context(), runtimedir.Layout{}, "", channel, strings.NewReader(""), io.Discard)
		if !errors.Is(err, errUnsupportedPlatform) {
			t.Fatalf("%s: Run error = %v, want errUnsupportedPlatform", channel, err)
		}
	}
}
