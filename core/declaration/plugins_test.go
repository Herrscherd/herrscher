package declaration

import (
	"errors"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestValidatePluginsNamesThePluginWhoseSettingIsBroken(t *testing.T) {
	broken := contracts.Plugin{Manifest: contracts.Manifest{Kind: "album", Config: []contracts.Setting{{Key: "root", Env: "ALBUM_ROOT", Kind: "colour"}}}}
	err := ValidatePlugins([]contracts.Plugin{{Manifest: contracts.Manifest{Kind: "plain"}}, broken})
	declErr, isDecl := errors.AsType[*Error](err)
	if !isDecl || declErr.Plugin != "album" || !errors.Is(err, contracts.ErrSettingKind) {
		t.Fatalf("ValidatePlugins = %v, want %v for album", err, contracts.ErrSettingKind)
	}
}

func TestABrokenInterfaceDoesNotStopTheDaemon(t *testing.T) {
	broken := contracts.Plugin{Manifest: contracts.Manifest{Kind: "album"}, UI: fstest.MapFS{contracts.UIDeclarationFile: {Data: []byte("{")}}}
	if err := ValidatePlugins([]contracts.Plugin{broken}); err != nil {
		t.Fatalf("ValidatePlugins = %v, want nil: a broken interface is left out at runtime", err)
	}
}
