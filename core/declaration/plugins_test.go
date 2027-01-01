package declaration

import (
	"errors"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher-contracts/ui"
)

func TestValidatePluginsNamesThePluginWhoseSettingIsBroken(t *testing.T) {
	broken := plugin.Plugin{Manifest: contracts.Manifest{Kind: "album", Config: []contracts.Setting{{Key: "root", Env: "ALBUM_ROOT", Kind: "colour"}}}}
	err := ValidatePlugins([]plugin.Plugin{{Manifest: contracts.Manifest{Kind: "plain"}}, broken})
	declErr, isDecl := errors.AsType[*Error](err)
	if !isDecl || declErr.Plugin != "album" || !errors.Is(err, plugin.ErrSettingKind) {
		t.Fatalf("ValidatePlugins = %v, want %v for album", err, plugin.ErrSettingKind)
	}
}

func TestABrokenInterfaceDoesNotStopTheDaemon(t *testing.T) {
	broken := plugin.Plugin{Manifest: contracts.Manifest{Kind: "album"}, UI: fstest.MapFS{ui.DeclarationFile: {Data: []byte("{")}}}
	if err := ValidatePlugins([]plugin.Plugin{broken}); err != nil {
		t.Fatalf("ValidatePlugins = %v, want nil: a broken interface is left out at runtime", err)
	}
}
