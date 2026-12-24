package connectors

import (
	"context"
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

var errNameHeld = errors.New("a connection holds the name")

type heldNames struct {
	held    []string
	locked  bool
	lockErr error
}

func (n *heldNames) Check(instance string) error {
	if slices.Contains(n.held, instance) {
		return errNameHeld
	}
	return nil
}

func (n *heldNames) Lock(context.Context) (func(), error) {
	if n.lockErr != nil {
		return nil, n.lockErr
	}
	n.locked = true
	return func() { n.locked = false }, nil
}

type terminalAdd struct {
	service Service
	names   *heldNames
	name    contracts.ConnectorName
	wrote   bool
}

func newTerminalAdd(t *testing.T) *terminalAdd {
	t.Helper()
	name, err := contracts.ParseConnectorName("box")
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(Open(t.TempDir(), "alpha"), connectorstest.New(t, "alpha").Connector())
	return &terminalAdd{service: service, names: &heldNames{}, name: name}
}

func (a *terminalAdd) run(t *testing.T, prompt func()) error {
	t.Helper()
	return NewTerminal(a.service, a.names).Add(t.Context(), a.name, func(commit Commit) error {
		prompt()
		return commit(func() error {
			a.wrote = true
			if !a.names.locked {
				t.Error("the write ran with the names unlocked")
			}
			return a.service.Add(t.Context(), Instance{Name: a.name.String(), Kind: connectorstest.KindPlain}, nil)
		})
	})
}

func TestATerminalAddWritesUnderTheLockAndReleasesIt(t *testing.T) {
	add := newTerminalAdd(t)
	if err := add.run(t, func() {
		if add.names.locked {
			t.Error("the names are locked while the operator answers")
		}
	}); err != nil {
		t.Fatal(err)
	}
	if !add.wrote || add.names.locked {
		t.Fatalf("wrote = %v, locked = %v, want a write and the lock released", add.wrote, add.names.locked)
	}
}

func TestATerminalAddRefusesAHeldNameBeforeItsPrompt(t *testing.T) {
	add := newTerminalAdd(t)
	add.names.held = []string{"box"}
	prompted := false
	if err := add.run(t, func() { prompted = true }); !errors.Is(err, errNameHeld) {
		t.Fatalf("add err = %v, want errNameHeld", err)
	}
	if prompted {
		t.Fatal("the operator was asked for a name already held")
	}
}

func TestATerminalAddWritesNothingWhenItsNameIsTakenDuringThePrompt(t *testing.T) {
	boom := errors.New("the lock cannot be taken")
	tests := []struct {
		name  string
		taken func(t *testing.T, add *terminalAdd)
		want  func(error) bool
	}{
		{
			name:  "by a connection",
			taken: func(_ *testing.T, add *terminalAdd) { add.names.held = []string{"box"} },
			want:  func(err error) bool { return errors.Is(err, errNameHeld) },
		},
		{
			name: "by an instance",
			taken: func(t *testing.T, add *terminalAdd) {
				t.Helper()
				if err := add.service.Add(t.Context(), Instance{Name: "box", Kind: connectorstest.KindPlain}, nil); err != nil {
					t.Fatal(err)
				}
			},
			want: func(err error) bool { _, exists := errors.AsType[*ExistsError](err); return exists },
		},
		{
			name:  "with the lock out of reach",
			taken: func(_ *testing.T, add *terminalAdd) { add.names.lockErr = boom },
			want:  func(err error) bool { return errors.Is(err, boom) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			add := newTerminalAdd(t)
			if err := add.run(t, func() { tt.taken(t, add) }); !tt.want(err) {
				t.Fatalf("add err = %v", err)
			}
			if add.wrote || add.names.locked {
				t.Fatalf("wrote = %v, locked = %v, want neither", add.wrote, add.names.locked)
			}
		})
	}
}
