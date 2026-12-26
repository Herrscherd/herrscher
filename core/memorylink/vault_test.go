package memorylink

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/skills"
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

func (m *vaultMemory) Locate(_ context.Context, key string) (contracts.Location, error) {
	if _, kept := m.nodes[key]; !kept {
		return contracts.Location{}, fmt.Errorf("note %q: %w", key, fs.ErrNotExist)
	}
	return contracts.Location{Link: "vault://" + key, File: key + ".md"}, nil
}

func (m *vaultMemory) Delete(_ context.Context, key string) error {
	if _, kept := m.nodes[key]; !kept {
		return fmt.Errorf("note %q: %w", key, fs.ErrNotExist)
	}
	delete(m.nodes, key)
	return nil
}

func resolveRemoteMemory(t *testing.T, mem contracts.Memory) contracts.Memory {
	t.Helper()
	natsURL, key := startRemoteMemory(t, mem)
	resolver := testResolver(t, true, natsURL)
	resolver.announceKey = key
	resolver.settle = quickSettle
	remote, _, err := resolver.Memory(t.Context(), remotePlugin(), func(string) string { return "" })
	if err != nil {
		t.Fatalf("remote resolve: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := remote.Close(); closeErr != nil {
			t.Errorf("close the remote memory: %v", closeErr)
		}
	})
	return remote
}

func TestARemoteMemoryIsProvisionedWithTheProjectAndAgentRoots(t *testing.T) {
	vault := &vaultMemory{fakeMemory: &fakeMemory{nodes: make(map[string]contracts.Node)}}
	remote, provisions := resolveRemoteMemory(t, vault).(contracts.Provisioner)
	if !provisions {
		t.Fatal("a memory that provisions its scopes does not resolve as a Provisioner")
	}
	if err := remote.EnsureProject(t.Context(), contracts.ProjectKey("game"), "game"); err != nil {
		t.Fatal(err)
	}
	if err := remote.EnsureAgent(t.Context(), contracts.AgentKey("scripter"), "scripter"); err != nil {
		t.Fatal(err)
	}
	if want := []string{contracts.ProjectKey("game"), contracts.AgentKey("scripter")}; !slices.Equal(vault.roots, want) {
		t.Fatalf("roots ensured over remote = %v, want %v", vault.roots, want)
	}
}

func TestANoteOfARemoteMemoryIsLocatedThenDeleted(t *testing.T) {
	const key = "notes/present"
	vault := &vaultMemory{fakeMemory: &fakeMemory{nodes: map[string]contracts.Node{key: {Key: key}}}}
	remote := resolveRemoteMemory(t, vault)
	locator, ok := remote.(contracts.Locator)
	if !ok {
		t.Fatal("a memory that locates its notes does not resolve as a Locator")
	}
	location, err := locator.Locate(t.Context(), key)
	if err != nil {
		t.Fatalf("locate over remote: %v", err)
	}
	if want := (contracts.Location{Link: "vault://notes/present", File: "notes/present.md"}); location != want {
		t.Errorf("location = %+v, want %+v", location, want)
	}
	deleter, ok := remote.(contracts.Deleter)
	if !ok {
		t.Fatal("a memory that deletes its notes does not resolve as a Deleter")
	}
	if err := deleter.Delete(t.Context(), key); err != nil {
		t.Fatalf("delete over remote: %v", err)
	}
	if _, kept := vault.nodes[key]; kept {
		t.Error("the note deleted over remote is still in the vault")
	}
	if _, err := locator.Locate(t.Context(), key); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("locate of an absent note = %v, want fs.ErrNotExist", err)
	}
	if err := deleter.Delete(t.Context(), key); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("delete of an absent note = %v, want fs.ErrNotExist", err)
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
	projected := skills.ProjectableMemory(slog.New(slog.DiscardHandler), resolveRemoteMemory(t, vault))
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
