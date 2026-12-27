package host

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/memorylink"
)

func TestTheTLSErrorsOfTheRemoteMemoryAreToldInFrench(t *testing.T) {
	messages := clitext.NewMessages()
	_, half := memorylink.NewResolver(memorylink.Settings{Messages: messages, Log: slog.New(slog.DiscardHandler), TLS: transport.TLSConfig{KeyFile: "/key.pem"}})
	for name, tc := range map[string]struct {
		err    error
		wants  []string
		absent string
	}{
		"half-configured": {half, []string{"configuré à moitié", transport.EnvTLSCA}, "half-configured"},
		"unusable CA":     {&transport.CAFileError{File: "/ca.pem"}, []string{"ne contient aucun certificat utilisable", "/ca.pem"}, "held no usable"},
	} {
		t.Run(name, func(t *testing.T) {
			got := LocalizeError(messages, i18n.French, tc.err).Error()
			for _, want := range tc.wants {
				if !strings.Contains(got, want) {
					t.Errorf("told %q, want it to name %q", got, want)
				}
			}
			if strings.Contains(got, tc.absent) {
				t.Errorf("told %q, still in English", got)
			}
		})
	}
}
