package host

import (
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/ciloop"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

type noticeRow struct {
	Session string            `json:"session"`
	Notice  *contracts.Notice `json:"notice"`
}

func listedNotices(t *testing.T, reg *cli.Registry, person string) []noticeRow {
	t.Helper()
	ctx := authz.WithPrincipal(t.Context(), authz.Principal{ID: person})
	result, err := reg.Dispatch(ctx, []string{"notice", "list", "--json"})
	if err != nil {
		t.Fatal(err)
	}
	text, err := cli.Render(clitext.NewMessages(), result, nil, true, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	var rows []noticeRow
	if err := json.Unmarshal([]byte(text), &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestAnAnnouncementReachesTheListOfTheOwnerOfItsSessionOnly(t *testing.T) {
	store := twoPersonState(t)
	sessions := newSessionTable(clitext.NewMessages(), fixedLanguageSource(i18n.English), store)
	sup := supervisor.NewSupervisor(t.Context(), "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(t.Context(), Options{Runtime: testRuntime(t), StatePath: filepath.Join(t.TempDir(), "state.json")}, store, sup, testApprovals(t), sessions)
	if err != nil {
		t.Fatal(err)
	}
	h := testHub(t, &hub{st: store, sessions: sessions, messages: clitext.NewMessages(), warnings: io.Discard, lang: i18n.English})
	ceiling := &supervisor.MemoryCeilingError{Cause: errors.New("signal: killed")}

	h.reportSessionFailure(supervisor.Session{Name: "alpha", Host: "box"}, supervisor.StageExited, ceiling)
	sessions.Notify(t.Context(), "alpha", ciloop.Red{Check: "unit", Failed: 1, Total: 3, Counted: true}.Notice("alpha", contracts.PullRequest{}))

	rows := listedNotices(t, reg, "ana")
	if len(rows) != 2 || rows[0].Session != "alpha" || rows[0].Notice == nil || rows[1].Notice == nil {
		t.Fatalf("the owner sees %+v, want the memory ceiling and the red check", rows)
	}
	requireCode(t, *rows[0].Notice, contracts.CodeMemoryCeiling)
	if args := requireArgNames(t, *rows[0].Notice, clitext.ParamName, clitext.ParamHost); args[clitext.ParamHost] != "box" {
		t.Fatalf("the ceiling names host %q, want box", args[clitext.ParamHost])
	}
	requireCode(t, *rows[1].Notice, contracts.CodeSessionChecksRed)
	if got := listedNotices(t, reg, "bob"); len(got) != 0 {
		t.Fatalf("another person sees %+v, want nothing", got)
	}
}
