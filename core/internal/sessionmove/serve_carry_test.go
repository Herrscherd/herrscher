package sessionmove

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
)

const carryLines = `{"uuid":"a","sessionId":"old"}` + "\n" + `{"uuid":"b","sessionId":"old"}`

func profileStores(t *testing.T) func(string) (conversation.Store, error) {
	t.Helper()
	stores := map[string]conversation.Store{
		"perso": {Backend: backendfixture.Kind, Profile: t.TempDir()},
		"pro":   {Backend: backendfixture.Kind, Profile: t.TempDir()},
	}
	return func(profile string) (conversation.Store, error) {
		store, ok := stores[profile]
		if !ok {
			return conversation.Store{}, errors.New("no such profile " + profile)
		}
		return store, nil
	}
}

func putTranscript(t *testing.T, store conversation.Store, token, content string) string {
	t.Helper()
	path, err := store.TranscriptPath("/src", token)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mustStore(t *testing.T, stores func(string) (conversation.Store, error), profile string) conversation.Store {
	t.Helper()
	store, err := stores(profile)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestServeUncarryDiscardsTheCopyFromTheTargetProfileOnly(t *testing.T) {
	stores := profileStores(t)
	source := mustStore(t, stores, "perso")
	target := mustStore(t, stores, "pro")
	sourceCopy := putTranscript(t, source, "copy", "{}\n")
	targetCopy := putTranscript(t, target, "copy", "{}\n")

	req := Request{Op: OpUncarry, Dir: "/src", Profile: "perso", Target: "pro", Token: "copy", Stores: stores}
	if err := Serve(context.Background(), req, nil, io.Discard, io.Discard); err != nil {
		t.Fatalf("Serve uncarry: %v", err)
	}
	if exists(targetCopy) {
		t.Fatal("the copy in the target profile must be removed")
	}
	if !exists(sourceCopy) {
		t.Fatal("the source profile must keep its transcript")
	}
}

func TestServeCarryCopiesFromTheSourceProfileIntoTheTargetUnderTheGivenToken(t *testing.T) {
	stores := profileStores(t)
	source := mustStore(t, stores, "perso")
	target := mustStore(t, stores, "pro")
	putTranscript(t, source, "old", carryLines+"\n")

	var stdout bytes.Buffer
	req := Request{Op: OpCarry, Dir: "/src", Profile: "perso", Target: "pro", Token: "old", Copy: "new", Stores: stores}
	if err := Serve(context.Background(), req, nil, &stdout, io.Discard); err != nil {
		t.Fatalf("Serve carry: %v", err)
	}
	var answer struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &answer); err != nil || answer.Token != "new" {
		t.Fatalf("answer = %q, %v; want token new", stdout.String(), err)
	}
	copied, err := target.TranscriptPath("/src", "new")
	if err != nil || !exists(copied) {
		t.Fatalf("the target profile must hold the copy, path %q, err %v", copied, err)
	}
	if got := mustRead(t, copied); !strings.Contains(got, `"sessionId":"new"`) {
		t.Fatalf("the copy must carry the new token, got %q", got)
	}
}

func TestServeCarryRefusesToOverwriteAnExistingTranscript(t *testing.T) {
	stores := profileStores(t)
	source := mustStore(t, stores, "perso")
	target := mustStore(t, stores, "pro")
	putTranscript(t, source, "old", carryLines+"\n")
	existing := putTranscript(t, target, "new", "{\"keep\":true}\n")

	req := Request{Op: OpCarry, Dir: "/src", Profile: "perso", Target: "pro", Token: "old", Copy: "new", Stores: stores}
	err := Serve(context.Background(), req, nil, io.Discard, io.Discard)
	if !errors.Is(err, conversation.ErrTokenTaken) {
		t.Fatalf("Serve carry err = %v, want ErrTokenTaken", err)
	}
	if got := mustRead(t, existing); got != "{\"keep\":true}\n" {
		t.Fatalf("the existing transcript was overwritten: %q", got)
	}
}

func TestServeCarryRefusesAnInvalidCopyToken(t *testing.T) {
	stores := profileStores(t)
	source := mustStore(t, stores, "perso")
	putTranscript(t, source, "old", carryLines+"\n")

	req := Request{Op: OpCarry, Dir: "/src", Profile: "perso", Target: "pro", Token: "old", Copy: "../escape", Stores: stores}
	if err := Serve(context.Background(), req, nil, io.Discard, io.Discard); !errors.Is(err, conversation.ErrInvalidToken) {
		t.Fatalf("Serve carry err = %v, want ErrInvalidToken", err)
	}
}
