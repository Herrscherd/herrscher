package declaration

import (
	"errors"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestValidatePluginsNamesThePluginWhoseDeclarationIsBroken(t *testing.T) {
	cases := []struct {
		name   string
		plugin contracts.Plugin
		want   error
	}{
		{"broken interface", contracts.Plugin{Manifest: contracts.Manifest{Kind: "album"}, UI: fstest.MapFS{contracts.UIDeclarationFile: {Data: []byte("{")}}}, contracts.ErrUIDeclaration},
		{"unknown setting kind", contracts.Plugin{Manifest: contracts.Manifest{Kind: "album", Config: []contracts.Setting{{Key: "root", Env: "ALBUM_ROOT", Kind: "colour"}}}}, contracts.ErrSettingKind},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePlugins([]contracts.Plugin{{Manifest: contracts.Manifest{Kind: "plain"}}, tc.plugin})
			declErr, isDecl := errors.AsType[*Error](err)
			if !isDecl || declErr.Plugin != "album" || !errors.Is(err, tc.want) {
				t.Fatalf("ValidatePlugins = %v, want %v for album", err, tc.want)
			}
		})
	}
}

func TestValidatePluginsAcceptsPluginsWithoutInterface(t *testing.T) {
	if err := ValidatePlugins([]contracts.Plugin{{Manifest: contracts.Manifest{Kind: "plain"}}}); err != nil {
		t.Fatalf("ValidatePlugins = %v, want nil", err)
	}
}
