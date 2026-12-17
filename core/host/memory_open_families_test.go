package host

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func hubOverRegistry(t *testing.T, st *state.State, reg *cli.Registry) *hub {
	t.Helper()
	return testHub(t, &hub{classOf: noConnectorVerbs, messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})
}

func assertDeclaredAdminLevel(t *testing.T, reg *cli.Registry, path []string) {
	t.Helper()
	steward := authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"session:revue": "steward"})
	if _, err := hubOverRegistry(t, steward, reg).authorize(withSessionPrincipal(context.Background(), "revue"), path); err == nil {
		t.Fatalf("%v ran for a steward session, although it declares admin", path)
	}
	operator := authzState(t, nil, map[string]string{"chat:1": "operator"})
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, authz.Principal{ID: "chat:1"})
	if _, err := hubOverRegistry(t, operator, reg).authorize(ctx, path); err != nil {
		t.Fatalf("an operator was refused %v: %v", path, err)
	}
}

func TestAMemoryVerbInTheOpenMemoryFamilyIsAdmittedAndKeepsItsDeclaredLevel(t *testing.T) {
	var warnings bytes.Buffer
	probePath := []string{"memory", "probe"}
	reg, err := buildRegistryWithPluginMemoryVerbs(t, i18n.English, &warnings, neutralMemoryVerbAt(probePath, adminAccess()))
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if warnings.Len() != 0 {
		t.Fatalf("a verb in an open family was set aside: %q", warnings.String())
	}
	path, _, taken, err := reg.Index().Resolve([]string{"memory", "probe"})
	if err != nil {
		t.Fatal(err)
	}
	if !taken || !slices.Equal(path, probePath) || !reg.Contributed(path) {
		t.Fatalf("the plugin memory verb in the open family is not the verb that runs: path %v, taken %v", path, taken)
	}
	assertDeclaredAdminLevel(t, reg, probePath)
}

func TestAPluginSkillMemoryVerbDeclaredAdminIsRefusedToStewardAndAdmittedToOperator(t *testing.T) {
	var warnings bytes.Buffer
	skillPath := []string{"skill", "probe"}
	reg, err := buildRegistryWithPluginMemoryVerbs(t, i18n.English, &warnings, neutralMemoryVerbAt(skillPath, adminAccess()))
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if warnings.Len() != 0 {
		t.Fatalf("a verb in the open skill family was set aside: %q", warnings.String())
	}
	assertDeclaredAdminLevel(t, reg, skillPath)
}

func TestAPluginMemoryVerbExtendingAHostMemoryVerbIsSetAsideAndTheHostStarts(t *testing.T) {
	var warnings bytes.Buffer
	extension := neutralMemoryVerbAt([]string{"memory", "locate", "--key"}, neutralKeyedReadAccess())
	reg, err := buildRegistryWithPluginMemoryVerbs(t, i18n.English, &warnings, extension)
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if !strings.Contains(warnings.String(), "overlaps") {
		t.Fatalf("no notice for the memory verb extending a host verb: %q", warnings.String())
	}
	path, _, taken, err := reg.Index().Resolve([]string{"memory", "locate", "--key", "x"})
	if err != nil {
		t.Fatal(err)
	}
	if !taken || !slices.Equal(path, []string{"memory", "locate"}) || reg.Contributed(path) {
		t.Fatalf("the host memory locate is not the verb that runs: path %v, taken %v", path, taken)
	}
}
