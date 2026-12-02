package host

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"runtime"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	obsidian "github.com/Herrscherd/herrscher-obsidian-memory"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestMemoryCutRouteReachesTheCutBodyThroughTheDefaultStore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("herrscher-obsidian-memory locate.go:48 builds a file://C:%5C… URL that url.Parse refuses under Windows; the fix belongs to that module, so this route is not checked here")
	}
	t.Setenv("OBSIDIAN_VAULT", t.TempDir())
	ctx := context.Background()
	mem, err := buildFirstMemory(ctx, NewMessages().owner)
	if err != nil {
		t.Fatal(err)
	}
	defer closeRead(mem)
	if _, ok := mem.(*obsidian.Memory); !ok {
		t.Fatalf("the default memory is %T, want the obsidian vault the notice names the route for", mem)
	}
	const marker = "cut-body-marker-7431"
	const key = "decisions/route-proof"
	if err = mem.Record(ctx, contracts.Node{Key: key, Kind: contracts.KindDecision, Title: "Route proof", Body: "the part cut from the recall says " + marker}); err != nil {
		t.Fatal(err)
	}

	found, err := searchMemory(ctx, clitext.NewMessages(), i18n.English, mem, contracts.Input{Args: map[string]string{"text": marker}})
	if err != nil {
		t.Fatal(err)
	}
	gotKey, _, _ := strings.Cut(found, "\t")
	if gotKey != key {
		t.Fatalf("memory search returned %q, want the key %q", found, key)
	}

	located, err := locateMemoryNode(ctx, mem, contracts.Input{Args: map[string]string{"key": gotKey}, JSON: true})
	if err != nil {
		t.Fatal(err)
	}
	var loc contracts.Location
	if err = json.Unmarshal([]byte(located), &loc); err != nil {
		t.Fatalf("memory locate --json = %q: %v", located, err)
	}
	path, err := url.Parse(loc.File)
	if err != nil {
		t.Fatalf("Location.File %q is not a URL: %v", loc.File, err)
	}
	body, err := os.ReadFile(path.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), marker) {
		t.Fatalf("the file named by memory locate does not hold the cut body:\n%s", body)
	}
}
