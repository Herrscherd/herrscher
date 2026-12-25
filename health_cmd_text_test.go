package main

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestDaemonDownTextNeutralisesTheSocketPath(t *testing.T) {
	text, err := daemonDownText(testMessages(), i18n.English, "/run/user/1000/herrscher/\x1b]52;c;ZQ==\a.sock")
	if err != nil {
		t.Fatalf("daemonDownText() error = %v", err)
	}
	if strings.ContainsRune(text, '\x1b') || strings.ContainsRune(text, '\a') {
		t.Fatalf("daemonDownText() carries a raw control:\n%q", text)
	}
	if want := `\x1b]52;c;ZQ==\a.sock`; !strings.Contains(text, want) {
		t.Errorf("daemonDownText() does not show the socket as %q:\n%s", want, text)
	}
}

func TestTheCheckoutOriginIsEmptyOutsideACheckout(t *testing.T) {
	if origin := checkoutOrigin(t.Context(), t.TempDir()); origin != "" {
		t.Errorf("checkoutOrigin() = %q, want empty outside a checkout", origin)
	}
}
