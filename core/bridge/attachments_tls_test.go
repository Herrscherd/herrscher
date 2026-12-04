package bridge

import (
	"crypto/tls"
	"net/http"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/tlspolicy/tlspolicytest"
)

func TestAnAttachmentFetchRefusesAServerThatSpeaksTLS12Only(t *testing.T) {
	client := pinnedClient(&http.Client{}, nil)
	tlspolicytest.RequireProtocolRefusal(t, tlspolicytest.RefusedBy(t, client, tlspolicytest.LegacyServer(t, &tls.Config{MaxVersion: tls.VersionTLS12}).URL))
}
