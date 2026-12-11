package manage

import (
	"flag"
	"slices"
	"testing"
)

func TestSetPlugins(t *testing.T) {
	mods := []string{"example.com/a", "example.com/b"}
	out, err := setPlugins(testMessages(), sample, mods)
	if err != nil {
		t.Fatal(err)
	}
	got, err := listPlugins(testMessages(), out)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, mods) {
		t.Fatalf("got %v, want %v", got, mods)
	}
}

func TestResolveStackDefault(t *testing.T) {
	mods, err := resolveStack(testMessages(), fixtureModules(), recommendedStack(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		modConsole,
		modHarbor,
		modBanyan,
		modLedger,
	}
	if !slices.Equal(mods, want) {
		t.Fatalf("got %v, want %v", mods, want)
	}
}

func TestResolveStackNoneDropsCategory(t *testing.T) {
	choices := map[string]string{"gateway": kindHarbor, "backend": "none", "memory": "none", "orchestrator": "none"}
	mods, err := resolveStack(testMessages(), fixtureModules(), choices, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{modConsole, modHarbor}
	if !slices.Equal(mods, want) {
		t.Fatalf("got %v, want %v", mods, want)
	}
}

func TestResolveStackExtrasDeduped(t *testing.T) {
	choices := map[string]string{"gateway": kindHarbor}
	mods, err := resolveStack(testMessages(), fixtureModules(), choices, []string{"example.com/x", modHarbor})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{modConsole, modHarbor, "example.com/x"}
	if !slices.Equal(mods, want) {
		t.Fatalf("got %v, want %v", mods, want)
	}
}

func TestResolveStackRejectsFlagLikeExtra(t *testing.T) {
	if _, err := resolveStack(testMessages(), fixtureModules(), map[string]string{"gateway": kindHarbor}, []string{"-insecure"}); err == nil {
		t.Fatal("expected error for flag-like --with value")
	}
}

func TestResolveStackUnknownKind(t *testing.T) {
	if _, err := resolveStack(testMessages(), fixtureModules(), map[string]string{"gateway": "bogus"}, nil); err == nil {
		t.Fatal("expected error for unknown kind")
	}
}

func TestResolveStackAllNoneKeepsInTree(t *testing.T) {
	choices := map[string]string{"gateway": "none", "backend": "none", "memory": "none", "orchestrator": "none", "extractor": "none"}
	mods, err := resolveStack(testMessages(), fixtureModules(), choices, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(mods, []string{modConsole}) {
		t.Fatalf("got %v, want %v", mods, []string{modConsole})
	}
}

func TestResolveStackAlwaysKeepsTheBuiltInModule(t *testing.T) {
	mods, err := resolveStack(testMessages(), fixtureModules(), map[string]string{"gateway": kindHarbor}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range mods {
		if m == modConsole {
			return
		}
	}
	t.Fatalf("in-tree module missing from %v", mods)
}

func TestStackFlagsSetCoversEveryStackFlag(t *testing.T) {
	for _, name := range []string{"gateway", "backend", "memory", "orchestrator", "extractor", "with"} {
		fs := flag.NewFlagSet("setup", flag.ContinueOnError)
		fs.String("gateway", "", "")
		fs.String("backend", "", "")
		fs.String("memory", "", "")
		fs.String("orchestrator", "", "")
		fs.String("extractor", "", "")
		fs.String("with", "", "")
		if err := fs.Parse([]string{"-" + name, "x"}); err != nil {
			t.Fatalf("parse -%s: %v", name, err)
		}
		if !stackFlagsSet(fs) {
			t.Errorf("stackFlagsSet false after -%s: the wizard would overwrite it", name)
		}
	}
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.String("gateway", "", "")
	if err := fs.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if stackFlagsSet(fs) {
		t.Error("stackFlagsSet true with no flags passed")
	}
}

func recommendedStack() map[string]string {
	choices := make(map[string]string)
	for _, cat := range categories() {
		choices[cat] = fixtureModules().recommendedKind(cat)
	}
	return choices
}
