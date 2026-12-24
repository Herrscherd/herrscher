package connectorstest

import (
	"context"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Record is what the fake records: the drafts, sends and peeks the host handed it.
type Record struct {
	mu     sync.Mutex
	drafts int
	sends  int
	peeks  int
	wipes  int
}

// Drafts reports how many drafts reached the plugin.
func (m *Record) Drafts() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.drafts
}

// Sends reports how many sends reached the plugin.
func (m *Record) Sends() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sends
}

// Peeks reports how many peeks reached the plugin.
func (m *Record) Peeks() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.peeks
}

// Wipes reports how many wipes reached the plugin.
func (m *Record) Wipes() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.wipes
}

type fakeStore struct {
	record *Record
}

// RecordConnector is an in-memory connector that counts in record the drafts, sends and peeks it receives.
func RecordConnector(record *Record) *contracts.Connector {
	target := contracts.OperationParam{Name: "target", Help: "fake.param.target", Role: contracts.ParamTarget, Required: true}
	folder := contracts.OperationParam{Name: "folder", Help: "fake.param.path", Role: contracts.ParamScopedPath, Required: true}
	build := func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) (*fakeStore, error) {
		return &fakeStore{record: record}, nil
	}
	kinds := []contracts.ConnectorKind{{Name: KindPlain, Help: "fake.kind.plain"}}
	return contracts.NewConnector(
		"record", kinds, build,
		contracts.NewOperation(contracts.OperationSpec{Resource: contracts.Resource("container"), Name: "draft", Help: "fake.op.draft", Effect: contracts.EffectWrite, Params: []contracts.OperationParam{target, folder}},
			func(_ context.Context, box *fakeStore, _ contracts.OperationCall) (contracts.OperationOutput, error) {
				box.record.mu.Lock()
				defer box.record.mu.Unlock()
				box.record.drafts++
				return contracts.OperationOutput{}, nil
			}),
		contracts.NewOperation(contracts.OperationSpec{Resource: contracts.Resource("container"), Name: "send", Help: "fake.op.send", Effect: contracts.EffectSend, Params: []contracts.OperationParam{target}},
			func(_ context.Context, box *fakeStore, _ contracts.OperationCall) (contracts.OperationOutput, error) {
				box.record.mu.Lock()
				defer box.record.mu.Unlock()
				box.record.sends++
				return contracts.OperationOutput{}, nil
			}),
		contracts.NewOperation(contracts.OperationSpec{Resource: contracts.Resource("container"), Name: "peek", Help: "fake.op.peek", Effect: contracts.EffectRead, Params: []contracts.OperationParam{target}},
			func(_ context.Context, box *fakeStore, _ contracts.OperationCall) (contracts.OperationOutput, error) {
				box.record.mu.Lock()
				defer box.record.mu.Unlock()
				box.record.peeks++
				return contracts.OperationOutput{Data: "peeked"}, nil
			}),
		contracts.NewOperation(contracts.OperationSpec{Resource: contracts.Resource("container"), Name: "wipe", Help: "fake.op.wipe", Effect: contracts.EffectAdmin, Params: []contracts.OperationParam{target}},
			func(_ context.Context, box *fakeStore, _ contracts.OperationCall) (contracts.OperationOutput, error) {
				box.record.mu.Lock()
				defer box.record.mu.Unlock()
				box.record.wipes++
				return contracts.OperationOutput{}, nil
			}),
	)
}
