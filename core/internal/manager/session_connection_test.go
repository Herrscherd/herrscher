package manager

import (
	"context"
	"errors"
	"testing"
)

func TestSessionConnectionRefusedAlongsideAnAccount(t *testing.T) {
	validated := false
	h := &Handler{validateConnection: func(context.Context, string, string) error {
		validated = true
		return nil
	}}
	err := h.checkSessionConnection(t.Context(), runtimeChoice{vendor: "banyan"}, "perso", "banyan:key-1")
	if !errors.Is(err, ErrAccountConnection) {
		t.Fatalf("checkSessionConnection with an account: err %v, want ErrAccountConnection", err)
	}
	if validated {
		t.Fatal("checkSessionConnection validated the connection although an account was chosen")
	}
}

func TestSessionConnectionIsValidatedAgainstTheVendorOfTheRuntime(t *testing.T) {
	var gotVendor, gotConnection string
	h := &Handler{validateConnection: func(_ context.Context, vendor, connID string) error {
		gotVendor, gotConnection = vendor, connID
		return nil
	}}
	if err := h.checkSessionConnection(t.Context(), runtimeChoice{vendor: "banyan"}, "", "banyan:key-1"); err != nil {
		t.Fatalf("checkSessionConnection refused a valid key: %v", err)
	}
	if gotVendor != "banyan" || gotConnection != "banyan:key-1" {
		t.Fatalf("validator got (%q, %q), want (banyan, banyan:key-1)", gotVendor, gotConnection)
	}
}

func TestSessionConnectionRefusalFromTheValidatorIsReturned(t *testing.T) {
	refusal := errors.New("not a key")
	h := &Handler{validateConnection: func(context.Context, string, string) error { return refusal }}
	if err := h.checkSessionConnection(t.Context(), runtimeChoice{vendor: "banyan"}, "", "banyan:sub-1"); !errors.Is(err, refusal) {
		t.Fatalf("checkSessionConnection err %v, want the validator refusal", err)
	}
}

func TestSessionConnectionWithoutAVendorIsRefused(t *testing.T) {
	h := newAccountHandler(t, func(_, _ string) error { return nil }, nil)
	h.validateConnection = func(context.Context, string, string) error { return nil }
	if err := h.checkSessionConnection(t.Context(), runtimeChoice{}, "", "banyan:key-1"); !errors.Is(err, ErrAccountVendor) {
		t.Fatalf("checkSessionConnection without a vendor: err %v, want ErrAccountVendor", err)
	}
}

func TestSessionWithoutConnectionSkipsTheCheck(t *testing.T) {
	h := &Handler{validateConnection: func(context.Context, string, string) error { return errors.New("must not run") }}
	if err := h.checkSessionConnection(t.Context(), runtimeChoice{vendor: "banyan"}, "perso", ""); err != nil {
		t.Fatalf("checkSessionConnection without a connection: %v", err)
	}
}

func TestNewSessionRecordKeepsTheChosenConnection(t *testing.T) {
	sess := newSessionRecord(createRequest{name: "revue", connection: "banyan:key-1"}, workspace{}, "", "", "")
	if sess.Connection != "banyan:key-1" {
		t.Fatalf("session connection = %q, want banyan:key-1", sess.Connection)
	}
}

func TestSessionConnectionWithoutAValidatorFailsClosed(t *testing.T) {
	h := &Handler{}
	if err := h.checkSessionConnection(t.Context(), runtimeChoice{vendor: "banyan"}, "", "banyan:key-1"); !errors.Is(err, ErrConnectionUnverified) {
		t.Fatalf("checkSessionConnection without a validator: err %v, want ErrConnectionUnverified", err)
	}
}
