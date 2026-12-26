package host

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type vaultMemory struct {
	*fakeMemory

	roots []string
}

func (m *vaultMemory) EnsureProject(_ context.Context, key, _ string) error {
	m.roots = append(m.roots, key)
	return nil
}

func (m *vaultMemory) EnsureAgent(_ context.Context, key, _ string) error {
	m.roots = append(m.roots, key)
	return nil
}

func resolveRemoteMemory(t *testing.T, mem contracts.Memory) contracts.Memory {
	t.Helper()
	natsURL, key := startRemoteMemory(t, mem)
	resolver := NewResolver(clitext.NewMessages(), categorySet(contracts.CategoryMemory), natsURL)
	resolver.SetAnnounceKey(key)
	remote, _, err := resolver.Memory(t.Context(), remotePlugin(), func(string) string { return "" })
	if err != nil {
		t.Fatalf("remote resolve: %v", err)
	}
	return remote
}

func TestARemoteMemoryIsProvisionedLikeALocalOne(t *testing.T) {
	vault := &vaultMemory{fakeMemory: &fakeMemory{nodes: map[string]contracts.Node{}}}
	provisionSeedScope(t.Context(), resolveRemoteMemory(t, vault), "game", "scripter")
	if want := []string{contracts.ProjectKey("game"), contracts.AgentKey("scripter")}; !slices.Equal(vault.roots, want) {
		t.Fatalf("roots ensured over remote = %v, want %v", vault.roots, want)
	}
}

func TestARemoteMemoryWithoutCapabilitiesDeclaresNone(t *testing.T) {
	remote := resolveRemoteMemory(t, recordingMem{})
	if _, ok := remote.(contracts.Provisioner); ok {
		t.Error("a memory that provisions nothing resolves as a Provisioner")
	}
	if _, ok := remote.(contracts.Locator); ok {
		t.Error("a memory that locates nothing resolves as a Locator")
	}
	if _, ok := remote.(contracts.Deleter); ok {
		t.Error("a memory that deletes nothing resolves as a Deleter")
	}
}

func TestALinkToAnAbsentNoteOfARemoteMemoryIsDropped(t *testing.T) {
	const present, absent = "notes/present", "notes/absent"
	vault := &vaultMemory{fakeMemory: &fakeMemory{nodes: map[string]contracts.Node{
		present: {Key: present, Links: []contracts.Link{{Rel: "see", To: absent}}},
	}}}
	projected := bridge.ProjectableMemory(slog.New(slog.DiscardHandler), resolveRemoteMemory(t, vault))
	found, err := projected.Recall(t.Context(), present, 1)
	if err != nil {
		t.Fatalf("recall a note linked to an absent one: %v", err)
	}
	if len(found.Root.Links) != 0 {
		t.Fatalf("links = %v, want the absent note dropped", found.Root.Links)
	}
	if _, err := projected.Recall(t.Context(), absent, 1); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("recall of an absent note = %v, want fs.ErrNotExist", err)
	}
}
