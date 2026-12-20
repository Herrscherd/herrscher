package host

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func noopCommand(path []string, params ...string) contracts.Cmd {
	return noopWith(path, true, params)
}

func optionalNoopCommand(path []string, params ...string) contracts.Cmd {
	return noopWith(path, false, params)
}

func noopWith(path []string, required bool, params []string) contracts.Cmd {
	builder := contracts.New(path...)
	for _, name := range params {
		builder = builder.Param(name, "", required)
	}
	return mustCmd(builder.Do(func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, nil
	}))
}

func redactionHub(t *testing.T) *hub {
	t.Helper()
	reg := newRegistry(clitext.NewMessages())
	cmds := []contracts.Cmd{
		noopCommand([]string{nsEnv, "set"}, paramKey, paramValue),
		noopCommand([]string{nsConfig, "set"}, paramKey, paramValue),
		noopCommand([]string{"notes", "write"}, "path"),
		optionalNoopCommand([]string{"agent", "create"}, "name", "mcp", "cmd"),
		optionalNoopCommand([]string{nsSession, "create"}, "name", "clone", "cmd"),
		optionalNoopCommand([]string{nsSession, "shell"}, "name", "cmd"),
	}
	for index := range cmds {
		if err := reg.Add(cmds[index]); err != nil {
			t.Fatal(err)
		}
	}
	if err := mountApproveFamily(reg, approveFamily{cliMessages: clitext.NewMessages(), lang: fixedLanguage(i18n.English)}); err != nil {
		t.Fatal(err)
	}
	return &hub{reg: reg}
}

func shownFor(t *testing.T, h *hub, args ...string) string {
	t.Helper()
	path, input, ok := h.reg.Index().Resolve(args)
	if !ok {
		t.Fatalf("%v does not resolve to a command", args)
	}
	return h.displaySubject(path, input, h.callSubject(path, input, args))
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
		{name: "agent create with an MCP command line", args: []string{"agent", "create", "--name", "a1", "--mcp", "npx srv --token hunter2"}, want: "agent create --mcp … --name a1"},
		{name: "session create with a clone URL holding a token", args: []string{"session", "create", "--name", "s2", "--clone", "https://u:hunter2@host.example/r.git"}, want: "session create --clone https://host.example/r.git --name s2"},
		{name: "session create with a clone URL whose password breaks the parse", args: []string{"session", "create", "--name", "s2", "--clone", "https://u:hunter2%zz@host.example/r.git"}, want: "session create --clone … --name s2"},
		{name: "session create with a clone URL whose password has a slash", args: []string{"session", "create", "--name", "s2", "--clone", "https://u:hun/ter2@host.example/r.git"}, want: "session create --clone … --name s2"},
		{name: "session create with a bare positional token", args: []string{"session", "create", "--name", "s2", "hunter2"}, want: "session create --name s2 …"},
		{name: "agent create with a bare positional token", args: []string{"agent", "create", "--name", "a1", "hunter2"}, want: "agent create --name a1 …"},
		{name: "session create with a token in the clone query", args: []string{"session", "create", "--name", "s2", "--clone", "https://host.example/r.git?token=hunter2"}, want: "session create --clone https://host.example/r.git?token=… --name s2"},
		{name: "session create with an access token in the clone query", args: []string{"session", "create", "--name", "s2", "--clone", "https://host.example/r.git?access_token=hunter2&x=1"}, want: "session create --clone https://host.example/r.git?access_token=…&x=… --name s2"},
		{name: "session create with a token in the clone fragment", args: []string{"session", "create", "--name", "s2", "--clone", "https://host.example/r.git#hunter2"}, want: "session create --clone https://host.example/r.git --name s2"},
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

func TestCommandsAndSSHRemotesStayReadable(t *testing.T) {
	h := redactionHub(t)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "agent create shows its backend command with the secret masked", args: []string{"agent", "create", "--name", "a1", "--cmd", "banyan --api-key hunter2"}, want: `agent create --cmd "banyan --api-key …" --name a1`},
		{name: "session create shows its backend command", args: []string{"session", "create", "--name", "s2", "--cmd", "banyan"}, want: "session create --cmd banyan --name s2"},
		{name: "a clone over ssh shows its remote", args: []string{"session", "create", "--name", "s2", "--clone", "git@host.example:team/r.git"}, want: "session create --clone git@host.example:team/r.git --name s2"},
		{name: "a clone without credentials stays as it is", args: []string{"session", "create", "--name", "s2", "--clone", "https://host.example/r.git"}, want: "session create --clone https://host.example/r.git --name s2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shownFor(t, h, tt.args...); got != tt.want {
				t.Fatalf("displayed subject = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSessionSwitchShowsItsCommand(t *testing.T) {
	reg := newRegistry(clitext.NewMessages())
	if err := reg.Add(noopCommand([]string{nsSession, "switch"}, "cmd")); err != nil {
		t.Fatal(err)
	}
	h := &hub{reg: reg}
	if got := shownFor(t, h, "session", "switch", "--cmd", "banyan"); got != "session switch --cmd banyan" {
		t.Fatalf("displayed subject = %q, want the command whole", got)
	}
}

func TestOtherVerbsKeepTheirSubject(t *testing.T) {
	h := redactionHub(t)
	if got := shownFor(t, h, "notes", "write", "--path", "a.md"); got != "notes write --path a.md" {
		t.Fatalf("displayed subject = %q, want the verb whole", got)
	}
}

func mustBeSecret(path []string, name string) bool {
	if len(path) > 0 && path[len(path)-1] == "set" && name == paramValue {
		return true
	}
	return slices.Contains(secretParamsOf(strings.Join(path, " ")), name)
}

func secretParamsOf(verb string) []string {
	switch verb {
	case "agent create":
		return []string{"mcp"}
	case "session create":
		return []string{"clone"}
	}
	return nil
}

func TestEverySecretParamOfTheRealRegistryIsMarked(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English}, st, sup, nil, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	specs, err := reg.Specs(i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, spec := range specs {
		for _, param := range spec.Params {
			if !mustBeSecret(spec.Path, param.Name) {
				continue
			}
			checked++
			input := contracts.Input{Args: map[string]string{param.Name: "https://u:hunter2@host.example/r.git"}}
			if strings.Contains(strings.Join(reg.Redacted(spec.Path, input), " "), "hunter2") {
				t.Errorf("%s --%s is not marked secret: its value would be displayed", strings.Join(spec.Path, " "), param.Name)
			}
		}
	}
	if checked < 4 {
		t.Fatalf("the guard saw %d secret params, want at least the four known ones", checked)
	}
}
