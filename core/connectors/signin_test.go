package connectors

import (
	"errors"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func writeNow(write func() error) error {
	return write()
}

func signInService(t *testing.T) (*connectorstest.Fake, Service, Instance) {
	t.Helper()
	fake := connectorstest.New(t, testFamily)
	service := NewService(Open(filepath.Join(t.TempDir(), "drives"), testFamily), fake.Connector())
	instance := Instance{Name: "box", Kind: connectorstest.KindTyped, Settings: map[string]string{"username": "alice"}}
	return fake, service, instance
}

func TestASignInOfANameTakenByAnotherSignInIsRefusedWhileTheFirstRuns(t *testing.T) {
	fake, service, instance := signInService(t)
	var nested, plain error
	fake.SetAfterClaim(func() {
		nested = service.SignInRecorded(t.Context(), instance, connector.SignInRun{}, writeNow)
		plain = service.Add(t.Context(), instance, nil)
	})
	if err := service.SignInRecorded(t.Context(), instance, connector.SignInRun{}, writeNow); err != nil {
		t.Fatalf("SignInRecorded: %v", err)
	}
	if !errors.Is(nested, ErrSignInNameBusy) {
		t.Fatalf("a second sign in of the name during the first = %v, want ErrSignInNameBusy", nested)
	}
	if !errors.Is(plain, ErrSignInNameBusy) {
		t.Fatalf("a plain add of the name during the sign in = %v, want ErrSignInNameBusy", plain)
	}
}

func TestASignInHoldsItsNameAndItsFilesUntilItsRecordingEnds(t *testing.T) {
	_, service, instance := signInService(t)
	name, err := contracts.ParseConnectorName(instance.Name)
	if err != nil {
		t.Fatalf("ParseConnectorName: %v", err)
	}
	var nested, held error
	err = service.SignInRecorded(t.Context(), instance, connector.SignInRun{}, func(write func() error) error {
		nested = service.SignInRecorded(t.Context(), instance, connector.SignInRun{}, writeNow)
		held = service.Free(t.Context(), name)
		return write()
	})
	if err != nil {
		t.Fatalf("SignInRecorded: %v", err)
	}
	if !errors.Is(nested, ErrSignInNameBusy) {
		t.Fatalf("a sign in of the name during the recording = %v, want ErrSignInNameBusy", nested)
	}
	if existing, ok := errors.AsType[*ExistsError](held); !ok || !existing.Kept {
		t.Fatalf("the first sign in's own files are not held during its recording: %v", held)
	}
}
