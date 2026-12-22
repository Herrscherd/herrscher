package usage

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/stagingtest"
)

func TestRefreshThatWritesSweepsAStaleStagingFileAndKeepsAFreshOne(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte(priceList)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	dir := t.TempDir()
	path := filepath.Join(dir, "prices.json")
	stale := filepath.Join(dir, ".prices.json.4242530")
	fresh := filepath.Join(dir, ".prices.json.4242531")
	stagingtest.Plant(t, stale, time.Hour)
	stagingtest.Plant(t, fresh, time.Second)
	source := &PriceSource{Path: path, URL: server.URL, Client: server.Client(), Now: time.Now}

	if err := source.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	stagingtest.Absent(t, stale)
	stagingtest.Present(t, fresh)
	stagingtest.Present(t, path)
}

func TestReadPathNeverTouchesTheStagingFilesOfThePriceFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "prices.json")
	if err := os.WriteFile(path, []byte(priceList), 0o600); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, ".prices.json.4242532")
	stagingtest.Plant(t, stale, time.Hour)
	source := &PriceSource{Path: path, Now: time.Now}

	source.due()
	source.loadFile()

	if source.Book().Empty() {
		t.Fatal("the read path did not load the price file")
	}
	stagingtest.Present(t, stale)
}

func TestLoadReadsTheListAnotherProcessDownloadedAndNeverDownloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prices.json")
	source := &PriceSource{Path: path, URL: "http://127.0.0.1:0", Now: time.Now}
	if !source.Load().Empty() {
		t.Fatal("Load without a file is not empty")
	}
	written := time.Now().Add(-time.Hour)
	for _, step := range []struct {
		model  string
		window int
	}{{"m-one", 100_000}, {"m-two", 200_000}} {
		list := fmt.Sprintf(`{%q:{"input_cost_per_token":1,"output_cost_per_token":1,"max_input_tokens":%d}}`, step.model, step.window)
		if err := os.WriteFile(path, []byte(list), 0o600); err != nil {
			t.Fatal(err)
		}
		written = written.Add(time.Minute)
		if err := os.Chtimes(path, written, written); err != nil {
			t.Fatal(err)
		}
		if rates, ok := source.Load().Lookup(step.model); !ok || rates.Window != step.window {
			t.Fatalf("%s = %+v, found %v; want a window of %d", step.model, rates, ok, step.window)
		}
	}
}
