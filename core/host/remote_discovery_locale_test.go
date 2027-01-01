package host

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/memorylink"
)

func TestRemoteDiscoveryFailureRendersInFrenchThroughTheHostCatalogue(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	_, cause := daemonlink.Subscribe(context.Background(), testRuntime(t), "instance-absente", protocol.EventCursor{})
	if cause == nil {
		t.Fatal("a daemon that is not running must refuse the events socket")
	}
	discovery := &memorylink.ResolveError{Attempts: 3, Elapsed: 2 * time.Second, Err: cause}
	const head = "résolveur : mémoire distante indisponible après 3 tentative(s) en 2s : socket d'événements "
	const tail = " : le démon ne répond pas sur sa socket d'événements"
	if got := errortext.Localize(clitext.NewMessages(), i18n.French, discovery).Error(); !strings.HasPrefix(got, head) || !strings.HasSuffix(got, tail) {
		t.Fatalf("discovery error = %q, want the French text %q ... %q", got, head, tail)
	}
}
