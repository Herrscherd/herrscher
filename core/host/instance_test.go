package host

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAnInventedInstanceIDIsKeptInTheStateAndToldInTheLanguageOfTheOperator(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	var told bytes.Buffer
	options := Options{Language: i18n.French, Warnings: &told}
	id, err := instanceKeeper(clitext.NewMessages(), slog.New(slog.DiscardHandler), options, state.NewState(path)).Register(instance.Request{})
	if err != nil {
		t.Fatalf("register = %v", err)
	}
	reloaded, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.InstanceID != id {
		t.Fatalf("the state keeps %q, want the invented id %q", reloaded.InstanceID, id)
	}
	if text := told.String(); !strings.Contains(text, id) || !strings.Contains(text, "généré") {
		t.Fatalf("told %q, want the invented id in French", text)
	}
}
