package connectors

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// ConnectionNames knows the names the connections of a family already use. Check refuses an instance a connection already holds. Lock keeps every other process from taking a name until it is released.
type ConnectionNames interface {
	Check(instance string) error
	Lock(ctx context.Context) (release func(), err error)
}

// Commit runs write once the name of the instance is found free again, with no other process able to take it meanwhile.
type Commit func(write func() error) error

// Terminal adds the instances the operator connects from a terminal, beside a daemon that may be adding others.
type Terminal struct {
	service Service
	names   ConnectionNames
}

// NewTerminal returns the additions of the instances of service, under the names that names keeps.
func NewTerminal(service Service, names ConnectionNames) Terminal {
	return Terminal{service: service, names: names}
}

// Add refuses name when an instance or a connection holds it, then runs add, which records through its commit argument. The operator may answer a prompt in between, so the name is checked again before anything is written.
func (t Terminal) Add(ctx context.Context, name contracts.ConnectorName, add func(commit Commit) error) error {
	if err := t.service.Free(ctx, name); err != nil {
		return err
	}
	if err := t.names.Check(name.String()); err != nil {
		return err
	}
	return add(func(write func() error) error { return t.commit(ctx, name, write) })
}

func (t Terminal) commit(ctx context.Context, name contracts.ConnectorName, write func() error) error {
	release, err := t.names.Lock(ctx)
	if err != nil {
		return err
	}
	defer release()
	err = t.service.unlisted(name)
	if err != nil {
		return err
	}
	err = t.names.Check(name.String())
	if err != nil {
		return err
	}
	return write()
}
