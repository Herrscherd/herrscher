package agent

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestEachFailureJoinedInAnErrorIsExplained(t *testing.T) {
	raw := errors.New("disk full")
	err := Explain(errors.Join(&NullProfileEntryError{Role: "worker"}, raw), "roled")
	text, _ := clitext.NewMessages().ErrorText(i18n.French, err)
	if _, typed := errors.AsType[*NullProfileEntryError](err); !typed || !errors.Is(err, raw) {
		t.Fatalf("Explain = %v, want both failures kept", err)
	}
	named, _ := clitext.NewMessages().ErrorText(i18n.French, Explain(&NullProfileEntryError{Role: "worker"}, "roled"))
	if want := named + "\ndisk full"; text != want {
		t.Fatalf("text = %q, want %q", text, want)
	}
}

func TestAnErrorNoMessageNamesIsLeftAlone(t *testing.T) {
	raw := errors.New("disk full")
	if err := Explain(raw, "roled"); !errors.Is(err, raw) || err.Error() != "disk full" {
		t.Fatalf("Explain = %v, want the error unchanged", err)
	}
	if err := Explain(nil, "roled"); err != nil {
		t.Fatalf("Explain(nil) = %v", err)
	}
}
