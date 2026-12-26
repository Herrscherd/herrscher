package sessioncmd

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func plain(res contracts.Result, err error) (string, error) {
	return cli.Render(clitext.NewMessages(), res, err, false, i18n.English)
}

func plainJSON(res contracts.Result, err error) (string, error) {
	return cli.Render(clitext.NewMessages(), res, err, true, i18n.English)
}

func mustText(t *testing.T, res contracts.Result) string {
	t.Helper()
	out, err := plain(res, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustJSON(t *testing.T, res contracts.Result) string {
	t.Helper()
	out, err := plainJSON(res, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
