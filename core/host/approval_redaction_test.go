package host

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func noopCommand(path []string, params ...string) contracts.Cmd {
	builder := contracts.New(path...)
	for _, name := range params {
		builder = builder.Param(name, "", true)
	}
	return builder.Do(func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, nil
	})
}

func redactionHub(t *testing.T) *hub {
	t.Helper()
	reg := newRegistry(clitext.NewMessages())
	for _, cmd := range []contracts.Cmd{
		noopCommand([]string{nsEnv, "set"}, paramKey, paramValue),
		noopCommand([]string{nsConfig, "set"}, paramKey, paramValue),
		noopCommand([]string{"notes", "write"}, "path"),
	} {
		if err := reg.Add(cmd); err != nil {
			t.Fatal(err)
		}
	}
	return &hub{reg: reg}
}

func shownFor(t *testing.T, h *hub, args ...string) string {
	t.Helper()
	path, input, ok := h.reg.Resolve(args)
	if !ok {
		t.Fatalf("%v does not resolve to a command", args)
	}
	return h.displaySubject(path, input, callSubject(path, input, args))
}

func TestSecretValuesAreNeverDisplayed(t *testing.T) {
	h := redactionHub(t)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "env set with --value=", args: []string{"env", "set", "--value=hunter2", "--key", "API_HOST"}, want: "env set --key API_HOST --value …"},
		{name: "env set with --value X", args: []string{"env", "set", "--value", "hunter2", "--key", "API_HOST"}, want: "env set --key API_HOST --value …"},
		{name: "env set with --value= last", args: []string{"env", "set", "--key", "API_HOST", "--value=hunter2"}, want: "env set --key API_HOST --value …"},
		{name: "env set with a stray positional", args: []string{"env", "set", "--key", "API_HOST", "--value", "hunter2", "hunter2"}, want: "env set --key API_HOST --value … …"},
		{name: "env set with a positional value", args: []string{"env", "set", "--key", "API_HOST", "hunter2"}, want: "env set"},
		{name: "config set with --value=", args: []string{"config", "set", "--value=hunter2", "--key", "mail.password"}, want: "config set --key mail.password --value …"},
		{name: "config set with --value X", args: []string{"config", "set", "--key", "mail.password", "--value", "hunter2"}, want: "config set --key mail.password --value …"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shownFor(t, h, tt.args...)
			if strings.Contains(got, "hunter2") {
				t.Fatalf("the displayed subject carries the value: %q", got)
			}
			if got != tt.want {
				t.Fatalf("displayed subject = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOtherVerbsKeepTheirSubject(t *testing.T) {
	h := redactionHub(t)
	if got := shownFor(t, h, "notes", "write", "--path", "a.md"); got != "notes write --path a.md" {
		t.Fatalf("displayed subject = %q, want the verb whole", got)
	}
}
