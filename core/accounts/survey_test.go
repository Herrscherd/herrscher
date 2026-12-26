package accounts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/declaration"
)

const (
	saysConnected    = "Logged in as the test account"
	saysDisconnected = "Not logged in"
)

func answering(text string) Runner {
	return func(context.Context, string, map[string]string) ([]byte, error) { return []byte(text), nil }
}

func TestSurveyListsTheNativeLoginsThenTheProfiles(t *testing.T) {
	store := newStore(t)
	if _, err := store.Create(backendfixture.Kind, mustName(t, "work")); err != nil {
		t.Fatal(err)
	}
	if err := store.SetDefault(t.Context(), backendfixture.Kind, mustName(t, "work")); err != nil {
		t.Fatal(err)
	}
	run := func(_ context.Context, _ string, env map[string]string) ([]byte, error) {
		if len(env) == 0 {
			return []byte(saysDisconnected), nil
		}
		return []byte(saysConnected), nil
	}
	listed, err := store.Survey(t.Context(), run)
	if err != nil {
		t.Fatal(err)
	}
	var want accountlist.List
	for _, vendor := range declaration.ProfileKinds() {
		state := StateOf(t.Context(), run, vendor, nil)
		want = append(want, accountlist.Account{Vendor: vendor, Name: contracts.NativeProfile, State: state})
	}
	want = append(want, accountlist.Account{Vendor: backendfixture.Kind, Name: "work", Default: true, State: accountlist.Connected})
	if !sameAccounts(listed, want) {
		t.Fatalf("Survey = %+v, want %+v", listed, want)
	}
}

func TestSurveyReadsTheStatesSideBySide(t *testing.T) {
	store := newStore(t)
	if _, err := store.Create(backendfixture.Kind, mustName(t, "work")); err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		var together sync.WaitGroup
		together.Add(len(declaration.ProfileKinds()) + 1)
		everyone := make(chan struct{})
		go func() {
			together.Wait()
			close(everyone)
		}()
		run := func(ctx context.Context, _ string, _ map[string]string) ([]byte, error) {
			together.Done()
			select {
			case <-everyone:
				return []byte(saysConnected), nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		started := time.Now()
		if _, err := store.Survey(t.Context(), run); err != nil {
			t.Fatal(err)
		}
		if waited := time.Since(started); waited != 0 {
			t.Fatalf("the survey waited %s, want every state read while the others were", waited)
		}
	})
}

func TestStateOfIsUnknownWithoutAnAnswer(t *testing.T) {
	silent := func(context.Context, string, map[string]string) ([]byte, error) {
		return nil, errors.New("not installed")
	}
	if state := StateOf(t.Context(), silent, backendfixture.Kind, nil); state != accountlist.Unknown {
		t.Fatalf("state = %s, want unknown", state)
	}
}

func TestStateOfGivesUpOnASilentVendorCLIAtItsLimit(t *testing.T) {
	silent := func(ctx context.Context, _ string, _ map[string]string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		state := StateOf(t.Context(), silent, backendfixture.Kind, nil)
		if waited := time.Since(started); state != accountlist.Unknown || waited != StatusLimit {
			t.Fatalf("state = %s after %s, want unknown after %s", state, waited, StatusLimit)
		}
	})
}

func TestOpenForLoginReopensOnlyADisconnectedProfile(t *testing.T) {
	for name, test := range map[string]struct {
		run      Runner
		reopened bool
	}{
		"disconnected": {answering(saysDisconnected), true},
		"connected":    {answering(saysConnected), false},
		"unknown":      {answering("no idea"), false},
	} {
		t.Run(name, func(t *testing.T) {
			store := newStore(t)
			created, err := store.OpenForLogin(t.Context(), test.run, backendfixture.Kind, mustName(t, "work"))
			if err != nil {
				t.Fatal(err)
			}
			opened, err := store.OpenForLogin(t.Context(), test.run, backendfixture.Kind, mustName(t, "work"))
			if test.reopened && (err != nil || opened != created) {
				t.Fatalf("OpenForLogin = %q, %v, want %q again", opened, err, created)
			}
			if !test.reopened && !errors.Is(err, ErrExists) {
				t.Fatalf("OpenForLogin = %v, want ErrExists", err)
			}
		})
	}
}

func sameAccounts(left, right accountlist.List) bool {
	a, errA := json.Marshal(left)
	b, errB := json.Marshal(right)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}
