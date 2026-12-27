package sessiontoken_test

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/access/sessiontoken"
)

func everySession(string) bool { return true }

func over() bool { return true }

func TestATokenIsStableAndBelongsToOneSession(t *testing.T) {
	var book sessiontoken.Book
	first := book.Issue("s1")
	if first == "" || first != book.Issue("s1") {
		t.Fatal("a session's token must not change while it runs")
	}
	if first == book.Issue("s2") {
		t.Fatal("two sessions share a token")
	}
	if !book.Matches("s1", first) || book.Matches("s2", first) {
		t.Fatal("a token must answer for its own session alone")
	}
	if book.Matches("s1", "") || book.Matches("s1", "guess") || book.Matches("ghost", "") {
		t.Fatal("an empty or a guessed token was accepted")
	}
}

func TestAForgottenTokenIsNeverAcceptedAgain(t *testing.T) {
	var book sessiontoken.Book
	old := book.Issue("s1")
	book.Forget("s1", over)
	if book.Matches("s1", old) {
		t.Fatal("the token of a closed session still answers")
	}
	if recreated := book.Issue("s1"); recreated == old || book.Matches("s1", old) {
		t.Fatal("a session recreated under the same name kept the token of the closed one")
	}
}

func TestForgettingASessionThatStillRunsKeepsItsToken(t *testing.T) {
	var book sessiontoken.Book
	token := book.Issue("s1")
	book.Forget("s1", func() bool { return false })
	if !book.Matches("s1", token) {
		t.Fatal("the token of a session replaced by its own restart was revoked")
	}
}

func TestALentTokenDiesWithItsContext(t *testing.T) {
	var book sessiontoken.Book
	ctx, end := context.WithCancel(t.Context())
	token := book.Lend(ctx, "s1", everySession)
	if !book.Matches("s1", token) {
		t.Fatal("the lent token is refused while its context lives")
	}
	if book.Matches("s2", token) {
		t.Fatal("the lent token answers for another session")
	}
	end()
	if book.Matches("s1", token) {
		t.Fatal("the lent token still answers after its context ended")
	}
}

func TestALentTokenAndTheSessionsOwnEndApart(t *testing.T) {
	var book sessiontoken.Book
	ctx, end := context.WithCancel(t.Context())
	lent := book.Lend(ctx, "s1", everySession)
	own := book.Issue("s1")
	end()
	if !book.Matches("s1", own) {
		t.Fatal("the session's token was revoked with the turn that ran beside it")
	}
	if book.Matches("s1", lent) {
		t.Fatal("the finished turn's token still answers")
	}
	book.Forget("s1", over)
	if book.Matches("s1", own) {
		t.Fatal("the session's token outlived its run")
	}
}

func TestNoTokenIsLentForeverNorToARefusedSession(t *testing.T) {
	var book sessiontoken.Book
	if token := book.Lend(context.Background(), "s1", everySession); token != "" {
		t.Fatal("a token was lent on a context that never ends")
	}
	ctx, end := context.WithCancel(t.Context())
	t.Cleanup(end)
	token := book.Lend(ctx, "gone", func(string) bool { return false })
	if token != "" || book.Matches("gone", token) {
		t.Fatal("a token was lent to a session that is not allowed one")
	}
}

func TestTheTokensOfSessionsNotKeptAreRevoked(t *testing.T) {
	var book sessiontoken.Book
	ctx, end := context.WithCancel(t.Context())
	t.Cleanup(end)
	gone, kept := book.Issue("gone"), book.Issue("kept")
	goneLent, keptLent := book.Lend(ctx, "gone", everySession), book.Lend(ctx, "kept", everySession)
	book.RevokeExcept(func(session string) bool { return session == "kept" })
	if book.Matches("gone", gone) || book.Matches("gone", goneLent) {
		t.Fatal("a token of a session that is gone still answers")
	}
	if !book.Matches("kept", kept) || !book.Matches("kept", keptLent) {
		t.Fatal("a token of a session that is still there was revoked")
	}
}
