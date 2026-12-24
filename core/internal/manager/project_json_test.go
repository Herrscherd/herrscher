package manager

import (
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
	return mustJSON(t, res)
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
