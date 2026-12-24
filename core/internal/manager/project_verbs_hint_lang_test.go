package manager

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestProjectVerbHintsReachTheCallerInFrench(t *testing.T) {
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

	wantName, err := h.messages.Text(i18n.French, clitext.ProjectHintName, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, nameErr := h.projectCreateRun(context.Background(), contracts.Input{Args: map[string]string{nameParam: "bad/name"}})
	invalid, ok = errors.AsType[*cli.InvalidValueError](nameErr)
	if !ok || invalid.Hint != wantName {
		t.Fatalf("name hint = %v, want the French hint %q", nameErr, wantName)
	}
}

func TestAProjectConnectionAlreadyListedIsWrittenInFrench(t *testing.T) {
	h, _ := governedShop(t)
	h.langMu.Lock()
	h.lang = i18n.French
	h.langMu.Unlock()

	err := h.projectFault("shop", fmt.Errorf("%w: %q in %q", projects.ErrConnectionListed, "c1", "shop"))
	want, textErr := h.messages.Text(i18n.French, clitext.ProjectConnectionListed, nil)
	if textErr != nil {
		t.Fatal(textErr)
	}
	localized, ok := errors.AsType[failureError](err)
	if !ok || localized.Text() != want {
		t.Fatalf("connection listed = %v, want the French text %q", err, want)
	}
}

func TestProjectRepoAddMessagesAreWrittenInFrench(t *testing.T) {
	workspace := t.TempDir()
	if err := os.Mkdir(filepath.Join(workspace, "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	h, _, st := projectFixture(t, workspace)
	addProjectFixture(t, st, "shop", "api")
	h.langMu.Lock()
	h.lang = i18n.French
	h.langMu.Unlock()

	wantHint, err := h.messages.Text(i18n.French, clitext.ProjectHintRepoName, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, nameErr := h.projectRepoAddRun(localCtx(), args("project", "shop", "repo", "bad/name"))
	invalid, ok := errors.AsType[*cli.InvalidValueError](nameErr)
	if !ok || invalid.Hint != wantHint {
		t.Fatalf("repo name hint = %v, want the French hint %q", nameErr, wantHint)
	}

	want, err := h.messages.Text(i18n.French, clitext.ProjectRepoAlready, clitext.Params{clitext.ParamRepo: "api", clitext.ParamProject: "shop"})
	if err != nil {
		t.Fatal(err)
	}
	_, listedErr := h.projectRepoAddRun(localCtx(), args("project", "shop", "repo", "api"))
	localized, ok := errors.AsType[failureError](listedErr)
	if !ok || localized.Text() != want || !errors.Is(listedErr, projects.ErrRepoListed) {
		t.Fatalf("repo already listed = %v, want the French text %q", listedErr, want)
	}
}
