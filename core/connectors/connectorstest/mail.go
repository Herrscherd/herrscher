package connectorstest

import (
	"context"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Mail is what a mail fake records: the drafts and the sends the host handed it.
type Mail struct {
	mu     sync.Mutex
	drafts int
	sends  int
	peeks  int
}

// Drafts reports how many drafts reached the plugin.
func (m *Mail) Drafts() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.drafts
}

// Sends reports how many sends reached the plugin.
func (m *Mail) Sends() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sends
}

// Peeks reports how many peeks reached the plugin.
func (m *Mail) Peeks() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.peeks
}

type fakeStore struct {
	mail *Mail
}

// MailConnector is an in-memory mail connector that records in mail the drafts, sends and peeks it receives.
func MailConnector(mail *Mail) *contracts.Connector {
	target := contracts.OperationParam{Name: "target", Help: "fake.param.target", Role: contracts.ParamTarget, Required: true}
	folder := contracts.OperationParam{Name: "folder", Help: "fake.param.path", Role: contracts.ParamScopedPath, Required: true}
	build := func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) (*fakeStore, error) {
		return &fakeStore{mail: mail}, nil
	}
	kinds := []contracts.ConnectorKind{{Name: KindPlain, Help: "fake.kind.plain"}}
	return contracts.NewConnector("mail", kinds, build,
		contracts.NewOperation(contracts.OperationSpec{Resource: contracts.Resource("container"), Name: "draft", Help: "fake.op.draft", Effect: contracts.EffectWrite, Params: []contracts.OperationParam{target, folder}},
			func(_ context.Context, box *fakeStore, _ contracts.OperationCall) (contracts.OperationOutput, error) {
				box.mail.mu.Lock()
				defer box.mail.mu.Unlock()
				box.mail.drafts++
				return contracts.OperationOutput{}, nil
			}),
		contracts.NewOperation(contracts.OperationSpec{Resource: contracts.Resource("container"), Name: "send", Help: "fake.op.send", Effect: contracts.EffectSend, Params: []contracts.OperationParam{target}},
			func(_ context.Context, box *fakeStore, _ contracts.OperationCall) (contracts.OperationOutput, error) {
				box.mail.mu.Lock()
				defer box.mail.mu.Unlock()
				box.mail.sends++
				return contracts.OperationOutput{}, nil
			}),
		contracts.NewOperation(contracts.OperationSpec{Resource: contracts.Resource("container"), Name: "peek", Help: "fake.op.peek", Effect: contracts.EffectRead, Params: []contracts.OperationParam{target}},
			func(_ context.Context, box *fakeStore, _ contracts.OperationCall) (contracts.OperationOutput, error) {
				box.mail.mu.Lock()
				defer box.mail.mu.Unlock()
				box.mail.peeks++
				return contracts.OperationOutput{Data: "peeked"}, nil
			}),
	)
}
