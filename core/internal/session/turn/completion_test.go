package turn

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
)

func TestATurnOfAPersonIsCompletedAsNotFromAnotherSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, message("hello"))
		fx.say(reply("hi"))
		synctest.Wait()
		if len(fx.completed) != 1 || !strings.HasSuffix(fx.completed[0], " false") {
			t.Fatalf("completed = %q, want one turn of a person", fx.completed)
		}
	})
}

func TestATurnSeededByAnotherSessionIsCompletedAsFromAnotherSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		brief := backlog.Handoff{Delegated: true, Exchange: exchange.Exchange{From: "lead", Genre: exchange.Brief}}
		if err := fx.Seed("find the bug", brief); err != nil {
			t.Fatal(err)
		}
		fx.say(reply("found"))
		synctest.Wait()
		if len(fx.completed) != 1 || !strings.HasSuffix(fx.completed[0], " true") {
			t.Fatalf("completed = %q, want one turn started by another session", fx.completed)
		}
	})
}
