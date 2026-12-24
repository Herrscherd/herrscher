package manager

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestARepoWithoutProjectIsRefusedWithAFrenchHint(t *testing.T) {
	h, _ := governedShop(t)
	h.langMu.Lock()
	h.lang = i18n.French
	h.langMu.Unlock()

	wantRepo, err := h.messages.Text(i18n.French, clitext.ProjectHintRepoProject, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, repoErr := h.resolveRepo("", "alpha")
	invalid, ok := errors.AsType[*cli.InvalidValueError](repoErr)
	if !ok || invalid.Hint != wantRepo {
		t.Fatalf("repo hint = %v, want the French hint %q", repoErr, wantRepo)
	}
}
