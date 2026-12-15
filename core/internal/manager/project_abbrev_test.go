package manager

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestProjectAbbrevIsSetShownAndCleared(t *testing.T) {
	h, _, _ := projectFixture(t, t.TempDir())
	ctx := localCtx()
	if _, err := h.projectCreateRun(ctx, args("name", "herrscher")); err != nil {
		t.Fatal(err)
	}

	res, err := h.projectAbbrevSetRun(ctx, jsonArgs("project", "herrscher", "abbrev", "HR"))
	if err != nil {
		t.Fatalf("set: %v", err)
	}
	if got, want := jsonBody(t, res), `{"name":"herrscher","abbrev":"HR","repos":[]}`; got != want {
		t.Fatalf("set --json = %s, want %s", got, want)
	}

	res, err = h.projectListRun(ctx, jsonArgs())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := jsonBody(t, res), `[{"name":"herrscher","abbrev":"HR","repos":[]}]`; got != want {
		t.Fatalf("list --json = %s, want %s", got, want)
	}

	res, err = h.projectAbbrevClearRun(ctx, jsonArgs("project", "herrscher"))
	if err != nil {
		t.Fatalf("clear: %v", err)
	}
	if got, want := jsonBody(t, res), `{"name":"herrscher","repos":[]}`; got != want {
		t.Fatalf("clear --json = %s, want %s", got, want)
	}
}

func TestProjectAbbrevRefusesMalformedValues(t *testing.T) {
	h, _, _ := projectFixture(t, t.TempDir())
	ctx := localCtx()
	if _, err := h.projectCreateRun(ctx, args("name", "neublox")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "nb", "NBX1", "TOOLONG", "N B"} {
		_, err := h.projectAbbrevSetRun(ctx, args("project", "neublox", "abbrev", bad))
		if _, refused := errors.AsType[*InvalidValueError](err); !refused {
			t.Fatalf("abbrev %q: got %v, want an InvalidValueError", bad, err)
		}
	}
}

func TestProjectAbbrevParseAcceptsOneToThreeUppercaseLetters(t *testing.T) {
	for _, good := range []string{"K", "KM", "KMD"} {
		if _, err := state.ParseAbbrev(good); err != nil {
			t.Fatalf("ParseAbbrev(%q): %v", good, err)
		}
	}
}
