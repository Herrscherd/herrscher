package keyproxy

import (
	"net/http"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/tlspolicy/tlspolicytest"
)

func TestTheUpstreamTransportRefusesAServerThatSpeaksTLS12Only(t *testing.T) {
	client := &http.Client{Transport: newTransport()}
	tlspolicytest.RequireProtocolRefusal(t, tlspolicytest.RefusedBy(t, client, tlspolicytest.LegacyServer(t).URL))
}
