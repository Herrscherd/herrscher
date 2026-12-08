package manage

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const (
	pluginCatalogChildEnv = "MANAGE_PLUGIN_CATALOG_CHILD"
	pluginCatalogMarker   = "plugin catalogue opens during write:"
)

type countingFS struct {
	fsys  fs.FS
	opens *int
}

func (c countingFS) Open(name string) (fs.File, error) {
	*c.opens++
	return c.fsys.Open(name)
}

func TestPluginCatalogIsNotReopenedPerRow(t *testing.T) {
	if os.Getenv(pluginCatalogChildEnv) == "1" {
		measurePluginCatalogOpens(t)
		return
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPluginCatalogIsNotReopenedPerRow$", "-test.count=1")
	cmd.Env = append(os.Environ(), pluginCatalogChildEnv+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child process failed: %v\n%s", err, out)
	}
	if !bytes.Contains(out, []byte(pluginCatalogMarker)) {
		t.Fatalf("child process did not report the catalogue opens:\n%s", out)
	}
}

func measurePluginCatalogOpens(t *testing.T) {
	t.Helper()
	var opens int
	contracts.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "manage-catalog-probe"},
		Catalog: countingFS{
			fsys: fstest.MapFS{
				"en.json": {Data: []byte("[]")},
				"fr.json": {Data: []byte("[]")},
			},
			opens: &opens,
		},
	})
	messages := clitext.NewMessages()
	if err := messages.Err(); err != nil {
		t.Fatal(err)
	}
	loaded := opens
	if loaded == 0 {
		t.Fatal("the registered plugin catalogue was never opened: the probe proves nothing")
	}
	rows := make([]PluginVersion, 200)
	for i := range rows {
		rows[i] = PluginVersion{Module: fmt.Sprintf("example.com/m%d", i), Installed: "v1.0.0", Latest: "v1.1.0", Pinned: i%2 == 0}
	}
	var out bytes.Buffer
	if err := writePluginRows(messages, &out, rows); err != nil {
		t.Fatal(err)
	}
	during := opens - loaded
	if _, err := fmt.Fprintf(os.Stdout, "%s %d\n", pluginCatalogMarker, during); err != nil {
		t.Fatal(err)
	}
	if during != 0 {
		t.Fatalf("writing %d rows opened the plugin catalogue %d times: the catalogue is reloaded per row", len(rows), during)
	}
	if strings.Count(out.String(), "\n") != len(rows) {
		t.Fatalf("writePluginRows wrote %d lines, want %d", strings.Count(out.String(), "\n"), len(rows))
	}
}
