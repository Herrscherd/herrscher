package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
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

func TestEachCertificateRefusalNamesItsOwnFault(t *testing.T) {
	cases := []struct {
		name    string
		refusal error
		english string
		french  string
	}{
		{"authority expired", devices.ErrAuthorityExpired, "the certificate of the device authority has expired", "le certificat de l'autorité des appareils a expiré"},
		{"authority unreadable", devices.ErrAuthorityFiles, "the device authority cannot be read or created: check the daemon's log", "l'autorité des appareils ne peut être lue ni créée : consultez le journal du daemon"},
		{"client certificate", devices.ErrCertificateExpired, "the client certificate is outside its validity period: check the clock of both machines, then pair the device again", "le certificat client est hors de sa période de validité : vérifiez l'heure des deux machines, puis réappairez l'appareil"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for lang, want := range map[i18n.Language]string{i18n.English: tc.english, i18n.French: tc.french} {
				if got := errortext.Localize(clitext.NewMessages(), lang, tc.refusal).Error(); got != want {
					t.Errorf("%v in %v = %q, want %q", tc.refusal, lang, got, want)
				}
			}
		})
	}
}
