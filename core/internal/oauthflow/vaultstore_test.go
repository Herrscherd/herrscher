package oauthflow

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

func TestVaultStoreKeepsBothTokensTogether(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	store := VaultStore{Dir: t.TempDir()}
	want := Tokens{AccessToken: "AT-stored", RefreshToken: "RT-stored", Expiry: freshTokens().Expiry}
	if err := store.Save(context.Background(), "drive.one", want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := store.Load(context.Background(), "drive.one")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.AccessToken != want.AccessToken || got.RefreshToken != want.RefreshToken || !got.Expiry.Equal(want.Expiry) {
		t.Fatalf("Load = %v, want the tokens that were saved", got)
	}
}

func TestVaultStoreAsksToSignInForAnUnknownSlot(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	store := VaultStore{Dir: t.TempDir()}
	if _, err := store.Load(context.Background(), "drive.missing"); !errors.Is(err, ErrNoTokens) {
		t.Fatalf("Load = %v, want ErrNoTokens", err)
	}
}

func TestVaultStoreKeepsTheNeedsSignInFlagAcrossAReopen(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	dir := t.TempDir()
	stale := Tokens{AccessToken: "AT-old", RefreshToken: goodRefresh, Expiry: time.Now().Add(-time.Hour), NeedsSignIn: true}
	if err := (VaultStore{Dir: dir}).Save(context.Background(), "drive.one", stale); err != nil {
		t.Fatalf("Save: %v", err)
	}

	reopened := VaultStore{Dir: dir}
	got, err := reopened.Load(context.Background(), "drive.one")
	if err != nil {
		t.Fatalf("Load after a reopen: %v", err)
	}
	if !got.NeedsSignIn || got.RefreshToken != goodRefresh {
		t.Fatalf("Load after a reopen = %v, want the refresh token kept and the sign in flag set", got)
	}

	provider := newFakeProvider(t)
	if _, err := NewRefresher(reopened, loopbackClient()).AccessFor(context.Background(), "drive.one", provider.endpoint()); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("Access of a marked instance after a reopen = %v, want ErrNeedsSignIn", err)
	}
	if _, refreshes := provider.counts(); refreshes != 0 {
		t.Fatalf("%d refresh calls for a marked instance after a reopen, want none", refreshes)
	}
}
