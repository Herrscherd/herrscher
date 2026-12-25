package host

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestCommandsVerbDescribesTheRegistry(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English}, st, sup, nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}

	out, err := dispatchText(ctx, reg, []string{"commands", "--json"})
	if err != nil {
		t.Fatalf("commands --json: %v", err)
	}
	var specs []struct {
		Path []string `json:"path"`
		Help string   `json:"help"`
	}
	if err := json.Unmarshal([]byte(out), &specs); err != nil {
		t.Fatalf("commands --json did not answer JSON: %v (%q)", err, out)
	}
	have := make(map[string]bool)
	for _, s := range specs {
		have[strings.Join(s.Path, " ")] = true
	}
	text, textErr := dispatchText(ctx, reg, []string{"commands"})
	if textErr != nil {
		t.Fatalf("bare commands: %v", textErr)
	}
	listed := helpLinePaths(text)
	leaves := reg.Index().Leaves()
	for index := range leaves {
		leaf := &leaves[index]
		path := strings.Join(leaf.Path, " ")
		if !have[path] {
			t.Errorf("commands --json omits %q", path)
		}
		if !listed[path] {
			t.Errorf("bare commands omits %q", path)
		}
	}
	requireMountedLeavesListed(t, reg, have, listed)
}

func requireMountedLeavesListed(t *testing.T, reg *cli.Registry, inJSON, inHelp map[string]bool) {
	t.Helper()
	for _, mounted := range [][]string{{"commands"}, {"health"}, {"whoami"}} {
		if _, ok := reg.Index().Mounted(mounted); !ok {
			t.Fatalf("%v is not a mounted leaf, the test proves nothing about mounted commands", mounted)
		}
		path := strings.Join(mounted, " ")
		if !inJSON[path] || !inHelp[path] {
			t.Errorf("the mounted leaf %q is missing from commands: json %t, help %t", path, inJSON[path], inHelp[path])
		}
	}
}

func helpLinePaths(text string) map[string]bool {
	paths := make(map[string]bool)
	for line := range strings.Lines(text) {
		var words []string
		for _, word := range strings.Fields(line) {
			if strings.HasPrefix(word, "[") || strings.HasPrefix(word, "--") {
				break
			}
			if bare, last := strings.CutSuffix(word, ":"); last {
				words = append(words, bare)
				break
			}
			words = append(words, word)
		}
		paths[strings.Join(words, " ")] = true
	}
	return paths
}

func mountCommands(t *testing.T, reg *cli.Registry, lang languageSource) {
	t.Helper()
	leaf, err := commandsNode(clitext.NewMessages(), lang, reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Mount(contracts.Native(), leaf); err != nil {
		t.Fatal(err)
	}
}

func TestSkillVerbsAreRegistered(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English}, st, sup, nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}

	have := make(map[string]bool)
	specs, specsErr := reg.Specs(i18n.English)
	if specsErr != nil {
		t.Fatal(specsErr)
	}
	for _, s := range specs {
		have[strings.Join(s.Path, " ")] = true
	}
	for _, want := range []string{"skill list"} {
		if !have[want] {
			t.Errorf("%q is not dispatched", want)
		}
	}
}

func TestCommandsVerbListsThenWarnsOnARawHelpText(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	raw := contracts.Family(mustName(t, "rawdemo"), contracts.RoleOperator,
		contracts.Leaf(mustName(t, "show"), contracts.EffectRead, func(context.Context, contracts.Input) (contracts.Result, error) { return contracts.Result{}, nil }).Help("rawdemo.help.undeclared"))
	if err := reg.Mount(contracts.Native(), raw); err != nil {
		t.Fatal(err)
	}
	mountCommands(t, reg, fixedLanguage(i18n.English))
	out, err := dispatchText(context.Background(), reg, []string{"commands"})
	if err != nil {
		t.Fatalf("commands must not fail on a raw help text: %v", err)
	}
	if !strings.Contains(out, "  rawdemo show") {
		t.Fatalf("commands output misses the listed command:\n%s", out)
	}
	if !strings.Contains(out, `command "rawdemo show"`) || !strings.Contains(out, "rawdemo.help.undeclared") {
		t.Fatalf("commands output does not warn with the command and the key:\n%s", out)
	}
}

func TestCommandsJSONWarnsThroughTheLogOnARawHelpText(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	raw := contracts.Family(mustName(t, "rawdemo"), contracts.RoleOperator,
		contracts.Leaf(mustName(t, "show"), contracts.EffectRead, func(context.Context, contracts.Input) (contracts.Result, error) { return contracts.Result{}, nil }).Help("rawdemo.help.undeclared"))
	if err := reg.Mount(contracts.Native(), raw); err != nil {
		t.Fatal(err)
	}
	mountCommands(t, reg, fixedLanguage(i18n.English))
	logs := warntest.CaptureDefaultLog(t)

	out, err := dispatchText(context.Background(), reg, []string{"commands", "--json"})
	if err != nil {
		t.Fatalf("commands --json must not fail on a raw help text: %v", err)
	}
	if !json.Valid([]byte(out)) {
		t.Fatalf("commands --json output is not JSON:\n%s", out)
	}
	logged := logs.String()
	if !strings.Contains(logged, "command help texts not fully rendered") {
		t.Fatalf("no warning logged for the raw help text:\n%s", logged)
	}
	if !strings.Contains(logged, "rawdemo show") || !strings.Contains(logged, "rawdemo.help.undeclared") {
		t.Fatalf("the logged warning does not name the command and the key:\n%s", logged)
	}
}
