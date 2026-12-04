package forgecreds

import (
	"crypto/tls"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/tlspolicy/tlspolicytest"
)

func TestTheForgeFlowRefusesAServerThatSpeaksTLS12Only(t *testing.T) {
	credentials := New(filepath.Join(t.TempDir(), "state.json"))
	tlspolicytest.RequireProtocolRefusal(t, tlspolicytest.RefusedBy(t, credentials.flow.http, tlspolicytest.LegacyServer(t, &tls.Config{MaxVersion: tls.VersionTLS12}).URL))
}
