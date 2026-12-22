package cli

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func loadHostTexts(t *testing.T) clitext.HostTexts {
	t.Helper()
	texts, err := clitext.LoadHostTexts()
	if err != nil {
		t.Fatal(err)
	}
	return texts
}

func noopHandler(context.Context, contracts.Input) (contracts.Result, error) {
	return contracts.Result{}, nil
}

func mountedSessionList(t *testing.T) *Registry {
	t.Helper()
	reg := NewRegistry(clitext.NewMessages())
	session, err := contracts.ParseName("session")
	if err != nil {
		t.Fatal(err)
	}
	list, err := contracts.ParseName("list")
	if err != nil {
		t.Fatal(err)
	}
	family := contracts.Family(session, contracts.RoleOperator, contracts.Leaf(list, contracts.EffectRead, noopHandler).Help(clitext.CmdHelpSessionList))
	if err := reg.tree.Insert(contracts.Native(), family); err != nil {
		t.Fatalf("insert: %v", err)
	}
	return reg
}

func mountedSessionSend(t *testing.T) *Registry {
	t.Helper()
	reg := NewRegistry(clitext.NewMessages())
	session, err := contracts.ParseName("session")
	if err != nil {
		t.Fatal(err)
	}
	send, err := contracts.ParseName("send")
	if err != nil {
		t.Fatal(err)
	}
	leaf := contracts.Leaf(send, contracts.EffectSend, noopHandler).
		Param("name", clitext.CmdParamSessionName, true).Param("text", clitext.CmdParamSessionSendText, true)
	if err := reg.tree.Insert(contracts.Native(), contracts.Family(session, contracts.RoleMember, leaf)); err != nil {
		t.Fatalf("insert: %v", err)
	}
	return reg
}

func TestIndexKeepsTheNamedSessionWhenARequiredParamIsMissing(t *testing.T) {
	reg := mountedSessionSend(t)
	path, input, ok := reg.Index().Resolve([]string{"session", "send", "--name", "revue"})
	if !ok || !slices.Equal(path, []string{"session", "send"}) {
		t.Fatalf("Resolve = %v, %v, want session send", path, ok)
	}
	if input.Args["name"] != "revue" {
		t.Fatalf("Resolve input.Args = %v, want the flag name revue kept", input.Args)
	}
	path, input, ok = reg.Index().Resolve([]string{"session", "send", "revue"})
	if !ok || !slices.Equal(path, []string{"session", "send"}) {
		t.Fatalf("Resolve = %v, %v, want session send", path, ok)
	}
	if !slices.Equal(input.Rest, []string{"revue"}) {
		t.Fatalf("Resolve input.Rest = %v, want the positional revue kept", input.Rest)
	}
}

func TestCheckRefusesAPathBothMountedAndListed(t *testing.T) {
	reg := mountedSessionList(t)
	err := reg.Index().Check([][]string{{"session", "list"}}, loadHostTexts(t))
	if !errors.Is(err, errDuplicateCommand) {
		t.Fatalf("Check = %v, want errDuplicateCommand", err)
	}
}

func TestCheckAllowsAPluginPathListedForAuthz(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	memory, err := contracts.ParseName("memory")
	if err != nil {
		t.Fatal(err)
	}
	restore, err := contracts.ParseName("restore")
	if err != nil {
		t.Fatal(err)
	}
	family := contracts.Family(memory, contracts.RoleOperator, contracts.Leaf(restore, contracts.EffectWrite, noopHandler).Help(clitext.CmdHelpSessionList))
	if err := reg.tree.Insert(contracts.PluginRoot(), family); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := reg.Index().Check([][]string{{"memory", "restore"}}, loadHostTexts(t)); err != nil {
		t.Fatalf("Check refused a plugin path listed for authz: %v", err)
	}
}

func TestCheckRefusesAPathUnderAListedFamily(t *testing.T) {
	reg := mountedSessionList(t)
	err := reg.Index().Check([][]string{{"session"}}, loadHostTexts(t))
	if !errors.Is(err, errDuplicateCommand) {
		t.Fatalf("Check = %v, want errDuplicateCommand for a listed family", err)
	}
}

func TestCheckAcceptsDisjointPaths(t *testing.T) {
	reg := mountedSessionList(t)
	if err := reg.Index().Check([][]string{{"session", "send"}}, loadHostTexts(t)); err != nil {
		t.Fatalf("Check = %v, want nil", err)
	}
}

func TestIndexKeepsTheArgumentsOfAMountedLeafAsPositionals(t *testing.T) {
	reg := mountedSessionList(t)
	path, input, ok := reg.Index().Resolve([]string{"session", "list", "extra"})
	if !ok || !slices.Equal(path, []string{"session", "list"}) {
		t.Fatalf("Resolve path = %v, %v, want session list", path, ok)
	}
	if !slices.Equal(input.Rest, []string{"extra"}) {
		t.Fatalf("Resolve input.Rest = %v, want [extra]", input.Rest)
	}
}

func TestIndexResolvesAMountedLeafGivenNoArgumentsToAnEmptyInput(t *testing.T) {
	reg := mountedSessionList(t)
	path, input, ok := reg.Index().Resolve([]string{"session", "list"})
	if !ok || !slices.Equal(path, []string{"session", "list"}) {
		t.Fatalf("Resolve = %v, %v, want session list", path, ok)
	}
	if len(input.Args) != 0 || len(input.Rest) != 0 {
		t.Fatalf("Resolve input = %+v, want empty", input)
	}
}

func TestMountedFactsCarryTheDaemonStateLockAndEffect(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	probe, err := contracts.ParseName("probe")
	if err != nil {
		t.Fatal(err)
	}
	write, err := contracts.ParseName("write")
	if err != nil {
		t.Fatal(err)
	}
	read, err := contracts.ParseName("read")
	if err != nil {
		t.Fatal(err)
	}
	family := contracts.Family(
		probe, contracts.RoleOperator,
		contracts.Leaf(write, contracts.EffectWrite, noopHandler),
		contracts.Leaf(read, contracts.EffectRead, noopHandler),
	).Daemon(contracts.DaemonRequired).StateLocked(true)
	if err := reg.tree.Insert(contracts.Native(), family); err != nil {
		t.Fatalf("insert: %v", err)
	}
	index := reg.Index()
	written, ok := index.Mounted([]string{"probe", "write"})
	if !ok || written.Daemon != contracts.DaemonRequired || !written.StateLocked || written.Effect != contracts.EffectWrite {
		t.Fatalf("Mounted write = %+v, %t, want daemon required, state locked and write", written, ok)
	}
	reading, ok := index.Mounted([]string{"probe", "read"})
	if !ok || reading.Effect != contracts.EffectRead {
		t.Fatalf("Mounted read = %+v, %t, want a read effect", reading, ok)
	}
}

func TestIndexResolvesARegistryCommandLikeRegistryResolve(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	if err := reg.Add(mustCmd(contracts.New("chat", "post").Do(noopHandler))); err != nil {
		t.Fatal(err)
	}
	args := []string{"chat", "post", "hello"}
	wantPath, _, wantOK := reg.resolve(args)
	gotPath, _, gotOK := reg.Index().Resolve(args)
	if gotOK != wantOK || !slices.Equal(gotPath, wantPath) {
		t.Fatalf("Index.Resolve = %v, %v, registry resolve = %v, %v", gotPath, gotOK, wantPath, wantOK)
	}
}

func mountedLeafWithRequiredParam(t *testing.T) *Registry {
	t.Helper()
	reg := NewRegistry(clitext.NewMessages())
	probe, err := contracts.ParseName("probe")
	if err != nil {
		t.Fatal(err)
	}
	read, err := contracts.ParseName("read")
	if err != nil {
		t.Fatal(err)
	}
	leaf := contracts.Leaf(read, contracts.EffectRead, noopHandler).Help(clitext.CmdHelpSessionList).Param("name", clitext.CmdParamMCPName, true)
	if err := reg.tree.Insert(contracts.Native(), contracts.Family(probe, contracts.RoleOperator, leaf)); err != nil {
		t.Fatalf("insert: %v", err)
	}
	return reg
}

func TestDispatchRefusesAMountedLeafWithoutItsRequiredArgument(t *testing.T) {
	reg := mountedLeafWithRequiredParam(t)
	path, _, ok := reg.Index().Resolve([]string{"probe", "read"})
	if !ok || !slices.Equal(path, []string{"probe", "read"}) {
		t.Fatalf("Resolve path = %v, %v, want probe read", path, ok)
	}
	if _, err := reg.Dispatch(t.Context(), []string{"probe", "read"}); !errors.Is(err, errMissingRequired) {
		t.Fatalf("Dispatch error = %v, want errMissingRequired", err)
	}
}

func mountedLeafWithKeys(t *testing.T, family, name, param string) *Registry {
	t.Helper()
	reg := NewRegistry(clitext.NewMessages())
	probe, err := contracts.ParseName(family)
	if err != nil {
		t.Fatal(err)
	}
	read, err := contracts.ParseName(name)
	if err != nil {
		t.Fatal(err)
	}
	leaf := contracts.Leaf(read, contracts.EffectRead, noopHandler).Param("name", param, false)
	if err := reg.tree.Insert(contracts.Native(), contracts.Family(probe, contracts.RoleOperator, leaf)); err != nil {
		t.Fatalf("insert: %v", err)
	}
	return reg
}

func TestCheckAcceptsAMountedLeafWhoseKeysHaveTheirText(t *testing.T) {
	reg := mountedLeafWithKeys(t, "mcp", "list", clitext.CmdParamMCPName)
	if err := reg.Index().Check(nil, loadHostTexts(t)); err != nil {
		t.Fatalf("Check = %v, want nil", err)
	}
}

func TestCheckRefusesAMountedLeafWhoseKeyHasNoTextInALanguage(t *testing.T) {
	reg := mountedLeafWithKeys(t, "mcp", "list", clitext.CmdParamMCPName)
	texts := loadHostTexts(t)
	delete(texts[i18n.French], string(clitext.CommandHelpKey([]string{"mcp", "list"})))
	if err := reg.Index().Check(nil, texts); !errors.Is(err, errUntextKey) {
		t.Fatalf("Check = %v, want errUntextKey for a derived key without its French text", err)
	}
}

func TestCheckRefusesAMountedLeafWhosePathHasNoText(t *testing.T) {
	reg := mountedLeafWithKeys(t, "probe", "read", clitext.CmdParamMCPName)
	if err := reg.Index().Check(nil, loadHostTexts(t)); !errors.Is(err, errUntextKey) {
		t.Fatalf("Check = %v, want errUntextKey for the key derived from probe read", err)
	}
}

func TestCheckRefusesAMountedParamWhoseKeyIsNotDeclared(t *testing.T) {
	reg := mountedLeafWithKeys(t, "mcp", "list", "cli.help.param.probe.name")
	if err := reg.Index().Check(nil, loadHostTexts(t)); !errors.Is(err, clitext.ErrUndeclaredKey) {
		t.Fatalf("Check = %v, want ErrUndeclaredKey", err)
	}
}

func TestCheckRefusesAMountedLeafWhoseRefusalKeyIsNotDeclared(t *testing.T) {
	mcp, err := contracts.ParseName("mcp")
	if err != nil {
		t.Fatal(err)
	}
	list, err := contracts.ParseName("list")
	if err != nil {
		t.Fatal(err)
	}
	reg := NewRegistry(clitext.NewMessages())
	leaf := contracts.Leaf(list, contracts.EffectRead, noopHandler).SessionRefusal("cli.host.fault.probe")
	if err := reg.Mount(contracts.Native(), contracts.Family(mcp, contracts.RoleOperator, leaf)); err != nil {
		t.Fatal(err)
	}
	if err := reg.Index().Check(nil, loadHostTexts(t)); !errors.Is(err, clitext.ErrUndeclaredKey) {
		t.Fatalf("Check = %v, want ErrUndeclaredKey", err)
	}
}

func TestVerbsKeepANativeCommandThatPrefixesAnother(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	for _, cmd := range []contracts.Cmd{mustCmd(contracts.New("probe").Do(noopHandler)), mustCmd(contracts.New("probe", "read").Do(noopHandler))} {
		if err := reg.Add(cmd); err != nil {
			t.Fatal(err)
		}
	}
	var listed []string
	for _, verb := range reg.Index().Verbs() {
		listed = append(listed, strings.Join(verb.Path, " "))
	}
	if !slices.Contains(listed, "probe") || !slices.Contains(listed, "probe read") {
		t.Fatalf("Verbs = %v, want both probe and probe read", listed)
	}
}

func TestVerbsReadAccessAndContributedOfAMountedLeaf(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	probe, err := contracts.ParseName("probe")
	if err != nil {
		t.Fatal(err)
	}
	write, err := contracts.ParseName("write")
	if err != nil {
		t.Fatal(err)
	}
	family := contracts.Family(probe, contracts.RoleOperator, contracts.Leaf(write, contracts.EffectWrite, noopHandler).Access(contracts.ResourceConnection))
	if err := reg.tree.Insert(contracts.PluginRoot(), family); err != nil {
		t.Fatalf("insert: %v", err)
	}
	var leaf *authz.Verb
	for _, verb := range reg.Index().Verbs() {
		if strings.Join(verb.Path, " ") == "probe write" {
			leaf = &verb
		}
	}
	if leaf == nil {
		t.Fatal("Verbs lacks the mounted leaf probe write")
	}
	if leaf.Access == nil || leaf.Access.Resource != contracts.ResourceConnection || leaf.Access.Level != contracts.EffectWrite.Level() {
		t.Fatalf("Verb.Access = %+v, want the connection resource at the write level of the mounted leaf", leaf.Access)
	}
	if !leaf.Contributed {
		t.Fatal("Verb.Contributed = false for a leaf under the plugin root, want true")
	}
}

func TestIndexKeepsTheNamedSessionWhateverTheFlagOrder(t *testing.T) {
	reg := mountedSessionSend(t)
	orders := map[string][]string{
		"unknown flag first": {"session", "send", "--inconnu", "x", "--name", "sam"},
		"unknown flag last":  {"session", "send", "--name", "sam", "--inconnu", "x"},
		"text without value": {"session", "send", "--text", "--name", "sam"},
		"text then name":     {"session", "send", "--text", "--name", "sam", "--text", "y"},
		"unknown flag glued": {"session", "send", "--inconnu=x", "--name", "sam"},
	}
	for label, args := range orders {
		_, input, ok := reg.Index().Resolve(args)
		if !ok {
			t.Fatalf("%s: Resolve refused the path", label)
		}
		if input.Args["name"] != "sam" {
			t.Fatalf("%s: input.Args = %v, want the named session sam kept", label, input.Args)
		}
		if slices.Contains(input.Rest, "x") {
			t.Fatalf("%s: input.Rest = %v, the value of an unknown flag became a positional", label, input.Rest)
		}
	}
}
