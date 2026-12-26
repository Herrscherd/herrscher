package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/devices"
)

func TestADeviceRefusalSpeaksTheLanguageOfTheOperator(t *testing.T) {
	const unknownDevice = "00000000000000000000000000000000"
	const unusedCode = "ABCDE-FGHJK"
	cases := []struct {
		name    string
		args    []string
		refusal error
		texts   map[i18n.Language]string
	}{
		{"no window", []string{"device", "approve", unusedCode}, devices.ErrNoPairingWindow, map[i18n.Language]string{
			i18n.English: "no pairing window is open: start one with `device pair`",
			i18n.French:  "aucune fenêtre d'appairage n'est ouverte : ouvrez-en une avec `device pair`",
		}},
		{"unknown device", []string{"device", "revoke", unknownDevice}, devices.ErrUnknownDevice, map[i18n.Language]string{
			i18n.English: "no device has that id (see `device list`)",
			i18n.French:  "aucun appareil n'a cet identifiant (voir `device list`)",
		}},
	}
	for _, tc := range cases {
		for lang, want := range tc.texts {
			t.Run(tc.name+" in "+lang.String(), func(t *testing.T) {
				stateDirWithConfig(t, `{"deviceListen":"127.0.0.1:7443"}`)
				reg, st := configuredDevices(t)
				localizeCommandErrors(clitext.NewMessages(), reg, st, newOperatorLanguage(lang))
				_, err := dispatchText(t.Context(), reg, tc.args)
				if !errors.Is(err, tc.refusal) {
					t.Fatalf("%v = %v, want %v", tc.args, err, tc.refusal)
				}
				if err.Error() != want {
					t.Errorf("%v = %q, want %q", tc.args, err.Error(), want)
				}
			})
		}
	}
}
