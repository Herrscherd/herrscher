package agent

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestSelfBinWarnsInTheClientLanguageWhenItCannotNameItself(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "english", lang: i18n.English, want: "approvals: this binary cannot name itself, so sessions materialize with no approval hook: no /proc"},
		{name: "french", lang: i18n.French, want: "approbations : ce binaire ne peut pas se nommer, les sessions se matérialisent donc sans crochet d'approbation : no /proc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			bin := selfBin(func() (string, error) { return "", errors.New("no /proc") }, &stderr, func() i18n.Language { return tc.lang })
			if bin != "" {
				t.Fatalf("selfBin = %q, want no binary when it cannot be named", bin)
			}
			if got := strings.TrimSpace(stderr.String()); got != tc.want {
				t.Fatalf("warning = %q, want %q", got, tc.want)
			}
		})
	}
}
