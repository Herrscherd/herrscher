package vault

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/core/internal/filelock"
)

type countingRing struct {
	mu      sync.Mutex
	secrets map[string]string
	reads   int
}

func (r *countingRing) Get(_, account string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reads++
	secret, ok := r.secrets[account]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return secret, nil
}

func (r *countingRing) Set(_, account, secret string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.secrets[account] = secret
	return nil
}

func (r *countingRing) Delete(_, account string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.secrets, account)
	return nil
}

func (r *countingRing) readCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reads
}

func (r *countingRing) resetReads() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reads = 0
}

func seededVault(t *testing.T, names ...string) (string, *countingRing) {
	t.Helper()
	ring := &countingRing{secrets: make(map[string]string)}
	dir := t.TempDir()
	v, err := openVault(context.Background(), dir, true, &ringGate{backend: ring, wait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if err := v.Set(name, "mcp_env", name+"-value"); err != nil {
			t.Fatal(err)
		}
	}
	return dir, ring
}

func TestValuesReadsEveryNameFromOneOpenOfTheVault(t *testing.T) {
	names := []string{"server-a-TOKEN", "server-a-HOST", "server-b-KEY", "server-c-SECRET"}
	dir, ring := seededVault(t, names...)
	ring.resetReads()
	if _, err := valuesWith(t.Context(), dir, names[:1], &ringGate{backend: ring, wait: time.Second}); err != nil {
		t.Fatal(err)
	}
	oneName := ring.readCount()
	ring.resetReads()
	values, err := valuesWith(t.Context(), dir, names, &ringGate{backend: ring, wait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if oneName == 0 {
		t.Fatal("no keyring read for one name: the test proves nothing")
	}
	if all := ring.readCount(); all != oneName {
		t.Fatalf("keyring reads for %d names = %d, want %d, the reads for one name: the vault is opened once per call", len(names), all, oneName)
	}
	for _, name := range names {
		if values[name] != name+"-value" {
			t.Fatalf("Values[%q] = %q, want its stored value", name, values[name])
		}
	}
}

func TestValuesLeavesOutANameWithNoEntry(t *testing.T) {
	dir, ring := seededVault(t, "server-a-TOKEN")
	values, err := valuesWith(t.Context(), dir, []string{"server-a-TOKEN", "server-a-GHOST"}, &ringGate{backend: ring, wait: time.Second})
	if err != nil {
		t.Fatalf("Values with a missing name = %v, want the present name read", err)
	}
	if len(values) != 1 || values["server-a-TOKEN"] != "server-a-TOKEN-value" {
		t.Fatalf("values = %v, want only the stored name", values)
	}
}

func TestValuesDoesNotWaitForAnotherReaderOfTheVault(t *testing.T) {
	names := []string{"server-a-TOKEN"}
	dir, ring := seededVault(t, names...)
	release, err := filelock.AcquireShared(t.Context(), filepath.Join(dir, lockFileName))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	type result struct {
		values map[string]string
		err    error
	}
	done := make(chan result, 1)
	go func() {
		values, err := valuesWith(t.Context(), dir, names, &ringGate{backend: ring, wait: time.Second})
		done <- result{values, err}
	}()
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("Values under another shared reader: %v", got.err)
		}
		if got.values["server-a-TOKEN"] != "server-a-TOKEN-value" {
			t.Fatalf("Values = %v", got.values)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Values waited for a shared reader: reads must take the shared lock")
	}
}
