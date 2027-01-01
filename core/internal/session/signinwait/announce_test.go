package signinwait_test

import (
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
)

type journal struct {
	lines []string
}

func (j *journal) note(what string, notice contracts.Notice) {
	j.lines = append(j.lines, what+" "+clitext.RenderNotice(i18n.English, notice))
}

func (j *journal) taking(what string) signinwait.Withdraw {
	return func(context.Context) { j.lines = append(j.lines, what) }
}

type journalRequest struct {
	*journal
}

func (r journalRequest) Post(_ context.Context, notice contracts.Notice) signinwait.Withdraw {
	r.note("post", notice)
	return r.taking("withdraw")
}

func (r journalRequest) Tell(_ context.Context, notice contracts.Notice) signinwait.Withdraw {
	r.note("tell", notice)
	return r.taking("forget")
}

func announcerInto(told *journal, opened *int) signinwait.Announcer {
	return signinwait.Announcer{
		Show: func(_ context.Context, notice contracts.Notice) { told.note("show", notice) },
		Open: func() signinwait.Request {
			*opened++
			return journalRequest{told}
		},
		Tell:    func(_ context.Context, notice contracts.Notice) { told.note("settle", notice) },
		Command: func(server string) string { return "connect " + server },
	}
}

func rendered(what string, code contracts.Code, args ...contracts.Arg) string {
	return what + " " + clitext.RenderNotice(i18n.English, contracts.Notice{Code: code, Args: args})
}

func TestEachServerIsAskedForInTheConversationThenOutsideIt(t *testing.T) {
	told, opened := &journal{}, 0
	withdraw := announcerInto(told, &opened).Ask(t.Context(), []string{"agenda", "cedar"})
	var want []string
	for _, server := range []string{"agenda", "cedar"} {
		for _, what := range []string{"show", "post", "tell"} {
			want = append(want, rendered(what, contracts.CodeMCPSignInRequired, contracts.Text(clitext.ParamName, server), contracts.Text(clitext.ParamCommand, "connect "+server)))
		}
	}
	if !slices.Equal(told.lines, want) {
		t.Fatalf("told %q, want %q", told.lines, want)
	}
	if opened != 1 {
		t.Fatalf("opened %d requests, want one for the whole wait", opened)
	}

	told.lines = nil
	withdraw(t.Context())
	if taken := []string{"forget", "withdraw", "forget", "withdraw"}; !slices.Equal(told.lines, taken) {
		t.Fatalf("took back %q, want %q", told.lines, taken)
	}
}

func TestGivingUpNamesEveryServerInOneMessage(t *testing.T) {
	told, opened := &journal{}, 0
	announcerInto(told, &opened).GiveUp(t.Context(), []string{"agenda", "cedar"})
	names := contracts.Text(clitext.ParamNames, "agenda, cedar")
	want := []string{rendered("show", contracts.CodeMCPSignInExpired, names), rendered("settle", contracts.CodeMCPSignInExpired, names)}
	if !slices.Equal(told.lines, want) {
		t.Fatalf("told %q, want %q", told.lines, want)
	}
	if opened != 0 {
		t.Fatalf("opened %d requests, want none: nobody has to act any more", opened)
	}
}
