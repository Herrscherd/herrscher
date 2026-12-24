package host

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

type routeMem struct {
	dir   string
	nodes map[string]contracts.Node
}

func (m *routeMem) Recall(_ context.Context, key string, _ int) (contracts.Subgraph, error) {
	n, ok := m.nodes[key]
	if !ok {
		return contracts.Subgraph{}, fmt.Errorf("routeMem: no node at key %q", key)
	}
	return contracts.Subgraph{Root: n}, nil
}

func (m *routeMem) Record(_ context.Context, n contracts.Node) error {
	m.nodes[n.Key] = n
	return os.WriteFile(m.fileOf(n.Key), []byte(n.Body), 0o600)
}

func (m *routeMem) Search(_ context.Context, q contracts.Query) ([]contracts.Node, error) {
	var hits []contracts.Node
	for _, n := range m.nodes {
		if strings.Contains(n.Body, q.Text) {
			hits = append(hits, n)
		}
	}
	return hits, nil
}

func (m *routeMem) Locate(_ context.Context, key string) (contracts.Location, error) {
	if _, ok := m.nodes[key]; !ok {
		return contracts.Location{}, fmt.Errorf("routeMem: no node at key %q", key)
	}
	return contracts.Location{File: fileURI(m.fileOf(key))}, nil
}

func (m *routeMem) fileOf(key string) string {
	return filepath.Join(m.dir, strings.ReplaceAll(key, "/", "_")+".md")
}

func (m *routeMem) Links(context.Context, string, string, string) error { return nil }
func (m *routeMem) Unlink(context.Context, string, string) error        { return nil }
func (m *routeMem) Close() error                                        { return nil }

func useRouteMem(t *testing.T) *routeMem {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	mem := &routeMem{dir: t.TempDir(), nodes: make(map[string]contracts.Node)}
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "fake-route", Category: contracts.CategoryMemory},
		Memory: func(context.Context, contracts.PluginConfig) (contracts.Memory, error) {
			return mem, nil
		},
	})
	return mem
}

func TestMemoryCutRouteReachesTheCutBodyThroughTheDefaultStore(t *testing.T) {
	mem := useRouteMem(t)
	ctx := context.Background()
	first, err := buildFirstMemory(ctx, clitext.NewMessages())
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(first)
	if got, ok := first.(*routeMem); !ok || got != mem {
		t.Fatalf("the default memory is %T, want the memory plugin the route is registered on", first)
	}
	const marker = "cut-body-marker-7431"
	const key = "decisions/route-proof"
	if err = first.Record(ctx, contracts.Node{Key: key, Kind: contracts.KindDecision, Title: "Route proof", Body: "the part cut from the recall says " + marker}); err != nil {
		t.Fatal(err)
	}

	found, err := searchMemory(ctx, clitext.NewMessages(), i18n.English, first, contracts.Input{Args: map[string]string{"text": marker}})
	if err != nil {
		t.Fatal(err)
	}
	gotKey, _, _ := strings.Cut(found, "\t")
	if gotKey != key {
		t.Fatalf("memory search returned %q, want the key %q", found, key)
	}

	located, err := renderedText(locateMemoryNode(ctx, first, contracts.Input{Args: map[string]string{"key": gotKey}}))
	if err != nil {
		t.Fatal(err)
	}
	path, err := url.Parse(located)
	if err != nil {
		t.Fatalf("locate = %q is not a URL: %v", located, err)
	}
	body, err := os.ReadFile(localPathOf(path))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), marker) {
		t.Fatalf("the file named by memory locate does not hold the cut body:\n%s", body)
	}
}

func fileURI(path string) string {
	slashed := filepath.ToSlash(path)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	return (&url.URL{Scheme: "file", Path: slashed}).String()
}

func TestFileURIRoundTripsThroughLocalPath(t *testing.T) {
	tests := []struct {
		name string
		path string
	}{
		{name: "posix absolute path", path: "/home/u/notes/a.md"},
		{name: "windows drive path", path: "C:/Users/u/notes/a.md"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := url.Parse(fileURI(tc.path))
			if err != nil {
				t.Fatalf("url.Parse(%q): %v", fileURI(tc.path), err)
			}
			if got, want := localPathOf(parsed), filepath.FromSlash(tc.path); got != want {
				t.Fatalf("localPathOf(%q) = %q, want %q", fileURI(tc.path), got, want)
			}
		})
	}
}

func localPathOf(location *url.URL) string {
	name := location.Path
	if len(name) >= 3 && name[0] == '/' && name[2] == ':' {
		name = name[1:]
	}
	return filepath.FromSlash(name)
}
