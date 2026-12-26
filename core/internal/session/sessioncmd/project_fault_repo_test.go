package sessioncmd

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestSessionSetProjectRefusesAnUnlinkedCallerBeforeTheProjectIsLooked(t *testing.T) {
	h, _, _, _ := announcedProjectFixture(t)
	_, err := h.needs().setProject(asPrincipal("chat:9"), args("name", "demo", "project", "ghost"))
	if !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("an unlinked caller learns about the project before being refused: got %v", err)
	}
}
