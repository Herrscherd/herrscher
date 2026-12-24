package manager

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestProjectReplyRendersTheTextItWasGiven(t *testing.T) {
	var h Handler
	res, err := h.projectReply(projects.Project{Name: "alpha"}, "projet alpha prêt")
	if err != nil {
		t.Fatal(err)
	}
	if got := mustText(t, res); got != "projet alpha prêt" {
		t.Fatalf("texte rendu = %q, attendu le texte donné", got)
	}
}
