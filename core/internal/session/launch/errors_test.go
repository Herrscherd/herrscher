package launch_test

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
)

func TestARefusedCatalogueEscapeCarriesItsNotice(t *testing.T) {
	cases := []struct {
		err  error
		text string
		code contracts.Code
	}{
		{launch.ErrModelRequired, "a model is required under the gateway-only route policy: without one the session would spawn on this machine's own vendor login", contracts.CodeModelRequired},
		{launch.ErrExplicitCmdRefused, "an explicit cmd is refused under the gateway-only route policy: it bypasses the model catalog; select a model instead", contracts.CodeExplicitCmdRefused},
	}
	for _, tc := range cases {
		if got := tc.err.Error(); got != tc.text {
			t.Fatalf("Error() = %q, want %q", got, tc.text)
		}
		notice, carried := errors.AsType[contracts.NoticeError](tc.err)
		if !carried || notice.Notice().Code != tc.code || len(notice.Notice().Args) != 0 {
			t.Fatalf("%v carries %+v, want %s alone", tc.err, notice, tc.code.Key())
		}
	}
}

func TestADisabledBackendSaysHowToEnableIt(t *testing.T) {
	requireText(
		t, &launch.BackendDisabledError{Vendor: "cedar"},
		`backend "cedar" is disabled in the configuration, so no new session can start on it. To enable it, run: herrscher config set backends.cedar.enabled true`,
		`le fournisseur « cedar » est désactivé dans la configuration : aucune session neuve ne peut démarrer dessus. Pour le réactiver, lance : herrscher config set backends.cedar.enabled true`,
	)
}
