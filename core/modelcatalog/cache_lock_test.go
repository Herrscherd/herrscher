package modelcatalog

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

func TestCacheUpdateHoldsOffASecondWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), CacheName)
	entered := make(chan struct{})
	release := make(chan struct{})
	first := make(chan error, 1)
	go func() {
		first <- atomicfile.Update(t.Context(), path, cacheFileMode, func([]byte) ([]byte, error) {
			close(entered)
			<-release
			return []byte("{}\n"), nil
		})
	}()
	<-entered
	second := make(chan error, 1)
	go func() {
		second <- persistRefreshed(t.Context(), clitext.NewMessages(), path, emptyDiscoveryCache(), nil)
	}()
	select {
	case err := <-second:
		t.Fatalf("second writer returned while the first held the cache lock: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatalf("first writer: %v", err)
	}
	if err := <-second; err != nil {
		t.Fatalf("second writer after release: %v", err)
	}
}
