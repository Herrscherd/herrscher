package host

import (
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
)

func renderAcrossSocket(t *testing.T, serverErr error, lang i18n.Language) string {
	t.Helper()
	layout := isolatedRuntimeDir(t)
	sock := testSocketPath(t, "n.sock")
	daemontest.Serve(t, layout, sock, &daemontest.Recorder{Err: serverErr})

	_, err := daemonlink.Dispatch(t.Context(), layout, sock, []string{"session", "close", "revue"})
	if err == nil {
		t.Fatal("the socket returned no failure")
	}
	_, rendered := cli.Render(clitext.NewMessages(), contracts.Result{}, err, false, lang)
	if rendered == nil {
		t.Fatal("render returned no error text")
	}
	return rendered.Error()
}

func TestSessionNotFoundCrossesTheSocketInTheCallerLanguage(t *testing.T) {
	notFound := &roster.NotFoundError{Name: "revue"}
	if got, want := renderAcrossSocket(t, notFound, i18n.French), "session « revue » introuvable"; got != want {
		t.Fatalf("fr = %q, want %q", got, want)
	}
	if got, want := renderAcrossSocket(t, notFound, i18n.English), "no session named revue"; got != want {
		t.Fatalf("en = %q, want %q", got, want)
	}
}

func TestSessionLimitCrossesTheSocketInTheCallerLanguage(t *testing.T) {
	limit := &lifecycle.LimitError{Max: 3}
	if got, want := renderAcrossSocket(t, limit, i18n.French), "limite de sessions atteinte : 3 sessions autorisées ; fermez-en une avant d'en créer une autre"; got != want {
		t.Fatalf("fr = %q, want %q", got, want)
	}
	if got, want := renderAcrossSocket(t, limit, i18n.English), "session limit reached: 3 sessions allowed; close one before creating another"; got != want {
		t.Fatalf("en = %q, want %q", got, want)
	}
}

func describeNoticeArgs(args []contracts.Arg) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		out = append(out, fmt.Sprintf("%s/%d=%v", a.Name(), a.Kind(), a.Value()))
	}
	return out
}
