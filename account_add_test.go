package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/accounts"
)

func TestAddAccountListsTheModelsOnceSignedIn(t *testing.T) {
	cases := map[string]struct {
		loginFlag string
		signedIn  bool
	}{
		"signed in": {"-test.list=^$", true},
		"refused":   {"-test.no-such-flag", false},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			saved := plugin.Default
			t.Cleanup(func() { plugin.Default = saved })
			plugin.Default = plugin.Registry{}
			plugin.Default.Register(plugin.Plugin{
				Manifest: contracts.Manifest{Kind: "alpha", Category: contracts.CategoryBackend},
				Declaration: &backend.Declaration{
					Home:   backend.HomeDeclaration{Env: "ALPHA_HOME"},
					Login:  backend.LoginDeclaration{Command: []string{os.Args[0], test.loginFlag}, Form: backend.LoginBrowser},
					Status: []string{os.Args[0], "-test.list=^$"},
				},
			})
			var reloaded []string
			reload := func(_ context.Context, vendor string) string {
				reloaded = append(reloaded, vendor)
				return "alpha lists two models"
			}
			var output bytes.Buffer
			err := addAccount(t.Context(), testMessages(), accounts.Store{Root: t.TempDir()}, "alpha", "work", reload, strings.NewReader(""), &output)
			if (err == nil) != test.signedIn {
				t.Fatalf("addAccount = %v, want success: %t", err, test.signedIn)
			}
			if (len(reloaded) == 1) != test.signedIn || strings.HasSuffix(output.String(), "alpha lists two models\n") != test.signedIn {
				t.Fatalf("reloaded %v, output %q, want the models listed: %t", reloaded, output.String(), test.signedIn)
			}
		})
	}
}
