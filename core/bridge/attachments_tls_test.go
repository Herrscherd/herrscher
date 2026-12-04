package bridge

import (
	"net/http"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/tlspolicy/tlspolicytest"
)

func TestAnAttachmentFetchRefusesAServerThatSpeaksTLS12Only(t *testing.T) {
	client := pinnedClient(&http.Client{}, nil)
	tlspolicytest.RequireProtocolRefusal(t, tlspolicytest.RefusedBy(t, client, tlspolicytest.LegacyServer(t).URL))
}
