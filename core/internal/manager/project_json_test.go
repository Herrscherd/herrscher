package manager

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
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
	ctx := localCtx()

	steps := []struct {
		name string
		run  func() (contracts.Result, error)
		want string
	}{
		{"create", func() (contracts.Result, error) {
			return h.projectCreateRun(ctx, jsonArgs("name", "shop"))
		}, `{"name":"shop","abbrev":"SP","repos":[]}`},
		{"repo-add", func() (contracts.Result, error) {
			return h.projectRepoAddRun(ctx, jsonArgs("project", "shop", "repo", "api"))
		}, `{"name":"shop","abbrev":"SP","repos":["api"]}`},
		{"show", func() (contracts.Result, error) {
			return h.projectShowRun(ctx, jsonArgs("name", "shop"))
		}, `{"name":"shop","abbrev":"SP","repos":["api"]}`},
		{"list", func() (contracts.Result, error) {
			return h.projectListRun(ctx, jsonArgs())
		}, `[{"name":"shop","abbrev":"SP","repos":["api"]}]`},
		{"repo-remove", func() (contracts.Result, error) {
			return h.projectRepoRemoveRun(ctx, jsonArgs("project", "shop", "repo", "api"))
		}, `{"name":"shop","abbrev":"SP","repos":[]}`},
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
	res, err := h.projectListRun(localCtx(), jsonArgs())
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
	ctx := localCtx()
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

func TestProjectInviteJSONCarriesTheToken(t *testing.T) {
	h, st := governedShop(t)
	res, err := h.projectInviteRun(asPrincipal("chat:1"), jsonArgs("project", "shop", "role", "read"))
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Name  string `json:"name"`
		Role  string `json:"role"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal([]byte(jsonBody(t, res)), &view); err != nil {
		t.Fatal(err)
	}
	if view.Name != "shop" || view.Role != "read" || view.Token == "" {
		t.Fatalf("the invitation JSON is %+v, want the project, the role and the token", view)
	}
	if len(st.ProjectInvites) == 0 || st.ProjectInvites[len(st.ProjectInvites)-1].Digest != state.InviteDigest(view.Token) {
		t.Fatal("the token in the JSON is not the one the invitation was issued with")
	}
}
