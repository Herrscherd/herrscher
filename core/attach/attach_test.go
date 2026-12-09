package attach

import (
	"context"
	"errors"
	"testing"
)

type stubFrontend struct{}

func (stubFrontend) Attach(context.Context, Request) error { return nil }

func withoutFrontend(t *testing.T) {
	t.Helper()
	previous := frontend
	frontend = nil
	t.Cleanup(func() { frontend = previous })
}

func TestCurrentReportsAMissingFrontend(t *testing.T) {
	withoutFrontend(t)
	if _, err := Current(); !errors.Is(err, ErrNoFrontend) {
		t.Fatalf("Current without a registered frontend = %v, want ErrNoFrontend", err)
	}
}

func TestCurrentReturnsTheRegisteredFrontend(t *testing.T) {
	withoutFrontend(t)
	want := stubFrontend{}
	Register(want)
	got, err := Current()
	if err != nil || got != Frontend(want) {
		t.Fatalf("Current after Register = %v, %v; want the registered frontend", got, err)
	}
}
