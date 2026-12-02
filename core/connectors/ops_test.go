package connectors

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

const (
	testFamily    = "drive"
	opLs       Op = "ls"
	opRead     Op = "read"
	opWrite    Op = "write"
	testSecret    = "topsecret"
)

func fakeService(t *testing.T, instances ...Instance) (*connectorstest.Fake, Service) {
	t.Helper()
	fake := connectorstest.New(t, testFamily)
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	for _, instance := range instances {
		var secrets map[string]string
		if instance.Kind == connectorstest.KindKeyed {
			secrets = map[string]string{"secret": testSecret}
		}
		if err := catalog.Add(t.Context(), instance, secrets, "secret"); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	return fake, NewService(catalog, fake.Connector())
}

const testInstance = "gdrive"

func (s Service) readText(ctx context.Context, caller Caller, path string) (string, error) {
	result, err := s.Run(ctx, caller, Request{Operation: string(opRead), Target: testInstance, Paths: map[string]string{"path": path}})
	return result.Text, err
}

func (s Service) readTo(ctx context.Context, caller Caller, path, dest string) (int64, error) {
	result, err := s.Run(ctx, caller, Request{Operation: string(opRead), Target: testInstance, Paths: map[string]string{"path": path}, Local: map[string]string{"to": dest}})
	return result.Bytes, err
}

func (s Service) write(ctx context.Context, caller Caller, path, source string) (int64, error) {
	result, err := s.Run(ctx, caller, Request{Operation: string(opWrite), Target: testInstance, Paths: map[string]string{"path": path}, Local: map[string]string{"from": source}})
	return result.Bytes, err
}

type listed struct {
	Name  string `json:"Name"`
	IsDir bool   `json:"IsDir"`
}

func (s Service) list(ctx context.Context, caller Caller, name, path string) ([]listed, error) {
	result, err := s.Run(ctx, caller, Request{Operation: string(opLs), Target: name, Paths: map[string]string{"path": path}})
	if err != nil {
		return nil, err
	}
	var items []listed
	if err := json.Unmarshal(result.Data, &items); err != nil {
		return nil, err
	}
	return items, nil
}
