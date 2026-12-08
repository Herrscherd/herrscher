package manager

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func jsonArgs(kv ...string) contracts.Input {
	in := args(kv...)
	in.JSON = true
	return in
}

func jsonBody(t *testing.T, res contracts.Result) string {
	t.Helper()
	body, ok := res.Data().(string)
	if !ok {
		t.Fatalf("data = %#v, want the JSON as a string", res.Data())
	}
	return body
}

func TestProjectVerbsAnswerTheWireFormWithJSON(t *testing.T) {
	workspace := t.TempDir()
	if err := os.Mkdir(filepath.Join(workspace, "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	h, _, _ := projectFixture(t, workspace)
	ctx := context.Background()

	steps := []struct {
		name string
		run  func() (contracts.Result, error)
		want string
	}{
		{"create", func() (contracts.Result, error) {
			return h.projectCreateRun(ctx, jsonArgs("name", "shop"))
		}, `{"name":"shop","repos":[]}`},
		{"repo-add", func() (contracts.Result, error) {
			return h.projectRepoAddRun(ctx, jsonArgs("project", "shop", "repo", "api"))
		}, `{"name":"shop","repos":["api"]}`},
		{"show", func() (contracts.Result, error) {
			return h.projectShowRun(ctx, jsonArgs("name", "shop"))
		}, `{"name":"shop","repos":["api"]}`},
		{"list", func() (contracts.Result, error) {
			return h.projectListRun(ctx, jsonArgs())
		}, `[{"name":"shop","repos":["api"]}]`},
		{"repo-remove", func() (contracts.Result, error) {
			return h.projectRepoRemoveRun(ctx, jsonArgs("project", "shop", "repo", "api"))
		}, `{"name":"shop","repos":[]}`},
	}
	for _, step := range steps {
		res, err := step.run()
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if got := jsonBody(t, res); got != step.want {
			t.Fatalf("%s --json = %s, want %s", step.name, got, step.want)
		}
	}
}

func TestProjectListWithJSONIsAnEmptyArrayWhenNoProject(t *testing.T) {
	h, _, _ := projectFixture(t, t.TempDir())
	res, err := h.projectListRun(context.Background(), jsonArgs())
	if err != nil {
		t.Fatal(err)
	}
	if got := jsonBody(t, res); got != "[]" {
		t.Fatalf("list --json without projects = %s, want []", got)
	}
}

func TestSessionSetProjectAnswersSessionProjectAndRepoWithJSON(t *testing.T) {
	h, _, st := projectFixture(t, "/ws")
	addProjectFixture(t, st, "shop", "api")
	addProjectFixture(t, st, "other", "api")
	ctx := context.Background()
	if _, err := h.sessionCreateRun(ctx, args("name", "demo", "project", "shop")); err != nil {
		t.Fatal(err)
	}

	res, err := h.sessionSetProjectRun(ctx, jsonArgs("name", "demo", "project", "other"))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"session":"demo","project":"other","repo":"api"}`
	if got := jsonBody(t, res); got != want {
		t.Fatalf("set-project --json = %s, want %s", got, want)
	}
}
