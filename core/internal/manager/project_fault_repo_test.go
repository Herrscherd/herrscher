package manager

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestAProjectRepositoryAlreadyListedIsWrittenInFrench(t *testing.T) {
	h, _ := governedShop(t)
	h.langMu.Lock()
	h.lang = i18n.French
	h.langMu.Unlock()

	err := h.projectFault("shop", fmt.Errorf("%w: %q in %q", projects.ErrRepoListed, "api", "shop"))
	want, textErr := h.messages.Text(i18n.French, clitext.ProjectRepoListed, nil)
	if textErr != nil {
		t.Fatal(textErr)
	}
	localized, ok := errors.AsType[failureError](err)
	if !ok || localized.Text() != want {
		t.Fatalf("repository listed = %v, want the French text %q", err, want)
	}
}

func TestSessionSetProjectRefusesAnUnlinkedCallerBeforeTheProjectIsLooked(t *testing.T) {
	h, _, _, _ := announcedProjectFixture(t)
	_, err := h.sessionSetProjectRun(asPrincipal("chat:9"), args("name", "demo", "project", "ghost"))
	if !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("an unlinked caller learns about the project before being refused: got %v", err)
	}
}
