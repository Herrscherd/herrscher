package manage

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const ambiguousCatalog = `[
  {"module": "example.test/acme/alpha-backend", "category": "backend", "kind": "alpha", "order": 1},
  {"module": "example.test/acme/alpha-skill", "category": "skills", "kind": "alpha", "order": 1},
  {"module": "example.test/acme/beta", "category": "gateway", "kind": "beta", "order": 1}
]`

func TestResolveModule(t *testing.T) {
	catalog, err := joinModules(nil, []byte(ambiguousCatalog))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, arg, module, version string
		wantErr                    error
	}{
		{name: "bare kind with a single match", arg: "beta", module: "example.test/acme/beta"},
		{name: "category and kind", arg: "backend/alpha", module: "example.test/acme/alpha-backend"},
		{name: "category and kind with a version", arg: "skills/alpha@v1.2.0", module: "example.test/acme/alpha-skill", version: "v1.2.0"},
		{name: "bare kind with a version", arg: "beta@v0.3.0", module: "example.test/acme/beta", version: "v0.3.0"},
		{name: "full module path passes through", arg: "example.test/someone/else@v1.0.0", module: "example.test/someone/else", version: "v1.0.0"},
		{name: "full module path without a catalog entry", arg: "example.test/someone/else", module: "example.test/someone/else"},
		{name: "module path outside the categories passes through", arg: "mod/a@v1.2.3", module: "mod/a", version: "v1.2.3"},
		{name: "ambiguous bare kind", arg: "alpha", wantErr: errAmbiguousPlugin},
		{name: "unknown bare kind", arg: "nope", wantErr: errUnknownPlugin},
		{name: "unknown category and kind", arg: "backend/nope", wantErr: errUnknownPlugin},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			module, version, err := resolveModule(clitext.NewMessages(), catalog, tc.arg)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			if module != tc.module || version != tc.version {
				t.Fatalf("resolveModule(%q) = (%q, %q), want (%q, %q)", tc.arg, module, version, tc.module, tc.version)
			}
		})
	}
}

func TestResolveModuleAmbiguityListsTheChoices(t *testing.T) {
	catalog, err := joinModules(nil, []byte(ambiguousCatalog))
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = resolveModule(clitext.NewMessages(), catalog, "alpha")
	if err == nil {
		t.Fatal("expected an ambiguity error")
	}
	for _, choice := range []string{"backend/alpha", "skills/alpha"} {
		if !strings.Contains(err.Error(), choice) {
			t.Fatalf("error %q does not name the choice %q", err, choice)
		}
	}
}

func TestEditTargetRefusesAVersionOnRemoveOnly(t *testing.T) {
	catalog, err := joinModules(nil, []byte(ambiguousCatalog))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, removeErr := editTarget(clitext.NewMessages(), catalog, verbRemove, "beta@v0.3.0"); !errors.Is(removeErr, errRemoveVersion) {
		t.Fatalf("remove with a version: error = %v, want errRemoveVersion", removeErr)
	}
	module, version, err := editTarget(clitext.NewMessages(), catalog, verbAdd, "beta@v0.3.0")
	if err != nil {
		t.Fatalf("add with a version: %v", err)
	}
	if module != "example.test/acme/beta" || version != "v0.3.0" {
		t.Fatalf("add with a version = (%q, %q), want the module and its version", module, version)
	}
}
