package host

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const deskFamily = "desk"

type memoryRemote struct {
	mu      sync.Mutex
	put     []string
	invites int
	seen    []contracts.Occupation
	capped  bool
}

func (r *memoryRemote) snapshot() ([]string, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.put), r.invites
}

func (r *memoryRemote) occupations() ([]contracts.Occupation, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.seen), r.capped
}

func (r *memoryRemote) recordEvents(call contracts.OperationCall) (contracts.OperationOutput, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = slices.Clone(call.Occupations)
	r.capped = call.OccupationsCapped
	return contracts.OperationOutput{}, nil
}

func deskOperations(remote *memoryRemote) *contracts.Connector {
	account := contracts.OperationParam{Name: "account", Help: "desk.param.account", Role: contracts.ParamTarget, Required: true}
	agendaPath := contracts.OperationParam{Name: "agenda", Help: "desk.param.agenda", Role: contracts.ParamScopedPath, Required: true}
	field := func(name string) contracts.OperationParam {
		return contracts.OperationParam{Name: name, Help: "desk.param." + name, Role: contracts.ParamValue}
	}
	requiredField := func(name string) contracts.OperationParam {
		param := field(name)
		param.Required = true
		return param
	}
	return contracts.NewConnector(
		deskFamily,
		[]contracts.ConnectorKind{{Name: "memory", Help: "desk.kind.memory"}},
		func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) (*memoryRemote, error) {
			return remote, nil
		},
		contracts.NewOperation(contracts.OperationSpec{
			Resource: contracts.ResourceConnection, Name: "events", Help: "desk.op.events", Effect: contracts.EffectRead,
			Params:      []contracts.OperationParam{account, field("from"), field("to"), field("zone")},
			Occupations: &contracts.OccupationWindow{From: "from", To: "to"},
		}, func(_ context.Context, r *memoryRemote, call contracts.OperationCall) (contracts.OperationOutput, error) {
			return r.recordEvents(call)
		}),
		contracts.NewOperation(contracts.OperationSpec{
			Resource: contracts.ResourceConnection, Name: "put", Help: "desk.op.put", Effect: contracts.EffectWrite, Proposable: true,
			Params:      []contracts.OperationParam{account, agendaPath, requiredField("title"), field("from"), field("to"), field("zone")},
			Occupations: &contracts.OccupationWindow{From: "from", To: "to"},
		}, func(_ context.Context, r *memoryRemote, call contracts.OperationCall) (contracts.OperationOutput, error) {
			if deskSlotTaken(call) {
				return contracts.OperationOutput{}, errDeskSlotTaken
			}
			title, _ := call.Value("title")
			r.mu.Lock()
			defer r.mu.Unlock()
			r.put = append(r.put, title)
			return contracts.OperationOutput{}, nil
		}),
		contracts.NewOperation(contracts.OperationSpec{Resource: contracts.ResourceConnection, Name: "invite", Help: "desk.op.invite", Effect: contracts.EffectAdmin, Params: []contracts.OperationParam{account, field("agenda"), field("event"), field("emails")}},
			func(_ context.Context, r *memoryRemote, _ contracts.OperationCall) (contracts.OperationOutput, error) {
				r.mu.Lock()
				defer r.mu.Unlock()
				r.invites++
				return contracts.OperationOutput{}, nil
			}),
	)
}

var errDeskSlotTaken = errors.New("desk: the slot is taken by a scheduled run")

func deskSlotTaken(call contracts.OperationCall) bool {
	fromText, _ := call.Value("from")
	toText, _ := call.Value("to")
	from, errFrom := time.Parse(time.RFC3339, fromText)
	to, errTo := time.Parse(time.RFC3339, toText)
	if errFrom != nil || errTo != nil {
		return true
	}
	for _, occupation := range call.Occupations {
		if occupation.Start.Before(to) && occupation.Start.Add(time.Minute).After(from) {
			return true
		}
	}
	return false
}
