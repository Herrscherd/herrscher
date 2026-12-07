package connectors

import (
	"errors"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestASignInOfANameTakenByAnotherSignInIsRefusedWhileTheFirstRuns(t *testing.T) {
	fake := connectorstest.New(t, testFamily)
	service := NewService(Open(filepath.Join(t.TempDir(), "drives"), testFamily), fake.Connector())
	instance := Instance{Name: "box", Kind: connectorstest.KindTyped, Settings: map[string]string{"username": "alice"}}
	var nested, plain error
	fake.SetAfterClaim(func() {
		_, nested = service.SignIn(t.Context(), instance, contracts.SignInRun{})
		plain = service.Add(t.Context(), instance, nil)
	})
	if _, err := service.SignIn(t.Context(), instance, contracts.SignInRun{}); err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	if !errors.Is(nested, ErrSignInNameBusy) {
		t.Fatalf("a second sign in of the name during the first = %v, want ErrSignInNameBusy", nested)
	}
	if !errors.Is(plain, ErrSignInNameBusy) {
		t.Fatalf("a plain add of the name during the sign in = %v, want ErrSignInNameBusy", plain)
	}
}

func TestASignInHoldsItsNameUntilItsRecordingEnds(t *testing.T) {
	fake := connectorstest.New(t, testFamily)
	service := NewService(Open(filepath.Join(t.TempDir(), "drives"), testFamily), fake.Connector())
	instance := Instance{Name: "box", Kind: connectorstest.KindTyped, Settings: map[string]string{"username": "alice"}}
	var nested error
	err := service.SignInRecorded(t.Context(), instance, contracts.SignInRun{}, func(write func() error) error {
		_, nested = service.SignIn(t.Context(), instance, contracts.SignInRun{})
		return write()
	})
	if err != nil {
		t.Fatalf("SignInRecorded: %v", err)
	}
	if !errors.Is(nested, ErrSignInNameBusy) {
		t.Fatalf("a sign in of the name during the recording = %v, want ErrSignInNameBusy", nested)
	}
}
