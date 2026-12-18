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

	res, err := h.projectAbbrevSetRun(ctx, jsonArgs("project", "herrscher", "abbrev", "KM"))
	if err != nil {
		t.Fatalf("set: %v", err)
	}
	if got, want := jsonBody(t, res), `{"name":"herrscher","abbrev":"KM","repos":[]}`; got != want {
		t.Fatalf("set --json = %s, want %s", got, want)
	}

	res, err = h.projectListRun(ctx, jsonArgs())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := jsonBody(t, res), `[{"name":"herrscher","abbrev":"KM","repos":[]}]`; got != want {
		t.Fatalf("list --json = %s, want %s", got, want)
	}

	res, err = h.projectAbbrevClearRun(ctx, jsonArgs("project", "herrscher"))
	if err != nil {
		t.Fatalf("clear: %v", err)
	}
	if got, want := jsonBody(t, res), `{"name":"herrscher","abbrev":"HR","repos":[]}`; got != want {
		t.Fatalf("clear --json = %s, want %s", got, want)
	}
}

func TestProjectAbbrevLowercaseIsStoredUppercase(t *testing.T) {
	h, _, _ := projectFixture(t, t.TempDir())
	ctx := localCtx()
	if _, err := h.projectCreateRun(ctx, args("name", "herrscher")); err != nil {
		t.Fatal(err)
	}
	res, err := h.projectAbbrevSetRun(ctx, jsonArgs("project", "herrscher", "abbrev", "km"))
	if err != nil {
		t.Fatalf("set km: %v", err)
	}
	if got, want := jsonBody(t, res), `{"name":"herrscher","abbrev":"KM","repos":[]}`; got != want {
		t.Fatalf("set km --json = %s, want %s", got, want)
	}
}

func TestProjectAbbrevRefusesMalformedValues(t *testing.T) {
	h, _, _ := projectFixture(t, t.TempDir())
	ctx := localCtx()
	if _, err := h.projectCreateRun(ctx, args("name", "neublox")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "NBX1", "TOOLONG", "N B", "N-", "É", "1"} {
		_, err := h.projectAbbrevSetRun(ctx, args("project", "neublox", "abbrev", bad))
		if _, refused := errors.AsType[*InvalidValueError](err); !refused {
			t.Fatalf("abbrev %q: got %v, want an InvalidValueError", bad, err)
		}
	}
}

func TestProjectAbbrevParseKeepsOneToThreeASCIILettersInUppercase(t *testing.T) {
	for good, want := range map[string]string{"K": "K", "km": "KM", "KmD": "KMD"} {
		abbrev, err := state.ParseAbbrev(good)
		if err != nil || abbrev.String() != want {
			t.Fatalf("ParseAbbrev(%q) = %q, %v, want %q", good, abbrev.String(), err, want)
		}
	}
}

func TestAReadOnlyMemberCannotSetOrClearTheAbbreviation(t *testing.T) {
	h, st := governedShop(t)
	if _, err := h.projectAbbrevSetRun(asPrincipal("chat:1"), args("project", "shop", "abbrev", "SH")); err != nil {
		t.Fatalf("an admin sets the abbreviation: %v", err)
	}

	_, err := h.projectAbbrevSetRun(asPrincipal("chat:2"), args("project", "shop", "abbrev", "XX"))
	if !errors.Is(err, state.ErrProjectRole) {
		t.Fatalf("a read-only member sets the abbreviation: got %v, want ErrProjectRole", err)
	}
	_, err = h.projectAbbrevSetRun(asPrincipal("chat:2"), args("project", "shop", "abbrev", "not valid"))
	if !errors.Is(err, state.ErrProjectRole) {
		t.Fatalf("a read-only member with a malformed value: got %v, want the role refusal first", err)
	}
	_, err = h.projectAbbrevClearRun(asPrincipal("chat:2"), args("project", "shop"))
	if !errors.Is(err, state.ErrProjectRole) {
		t.Fatalf("a read-only member clears the abbreviation: got %v, want ErrProjectRole", err)
	}
	if got := mustProject(t, st, "shop").Abbrev.String(); got != "SH" {
		t.Fatalf("abbrev = %q after the refusals, want SH", got)
	}
}
