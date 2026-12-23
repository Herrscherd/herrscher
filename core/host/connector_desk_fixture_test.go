package host

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"sync"
	"testing/fstest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const deskFamily = "desk"

type memoryRemote struct {
	mu      sync.Mutex
	put     []string
	authors []string
	invites int
	seen    []contracts.Occupation
	capped  bool
}

func (r *memoryRemote) snapshot() ([]string, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.put), r.invites
}

func (r *memoryRemote) signedBy() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.authors)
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
	author := contracts.OperationParam{Name: "author", Help: "desk.param.author", Role: contracts.ParamValue, OperatorOnly: true}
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
			Params:      []contracts.OperationParam{account, agendaPath, requiredField("title"), field("from"), field("to"), field("zone"), author},
			Occupations: &contracts.OccupationWindow{From: "from", To: "to"},
		}, func(_ context.Context, r *memoryRemote, call contracts.OperationCall) (contracts.OperationOutput, error) {
			if deskSlotTaken(call) {
				return contracts.OperationOutput{}, errDeskSlotTaken
			}
			title, _ := call.Value("title")
			r.mu.Lock()
			defer r.mu.Unlock()
			r.put = append(r.put, title)
			if author, signed := call.Value("author"); signed {
				r.authors = append(r.authors, author)
			}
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

func deskCatalog() fs.FS {
	return fstest.MapFS{
		"en.json": {Data: []byte(deskEnglish)},
		"fr.json": {Data: []byte(deskFrench)},
	}
}

const deskEnglish = `[
 {"id": "desk.kind.memory", "description": "Help of the desk memory kind", "other": "a desk kept in memory"},
 {"id": "desk.op.events", "description": "Help of the desk events operation", "other": "lists the events of an agenda"},
 {"id": "desk.op.put", "description": "Help of the desk put operation", "other": "adds an event to an agenda"},
 {"id": "desk.op.invite", "description": "Help of the desk invite operation", "other": "invites guests to an event"},
 {"id": "desk.param.account", "description": "Help of the desk account param", "other": "the account of the desk"},
 {"id": "desk.param.agenda", "description": "Help of the desk agenda param", "other": "the agenda of the desk"},
 {"id": "desk.param.title", "description": "Help of the desk title param", "other": "the title of the event"},
 {"id": "desk.param.author", "description": "Help of the desk author param", "other": "the author the operator signs for"},
 {"id": "desk.param.from", "description": "Help of the desk from param", "other": "the start of the event"},
 {"id": "desk.param.to", "description": "Help of the desk to param", "other": "the end of the event"},
 {"id": "desk.param.zone", "description": "Help of the desk zone param", "other": "the time zone of the event"},
 {"id": "desk.param.event", "description": "Help of the desk event param", "other": "the event to invite to"},
 {"id": "desk.param.emails", "description": "Help of the desk emails param", "other": "the guest addresses"}
]`

const deskFrench = `[
 {"id": "desk.kind.memory", "description": "Aide du genre desk memory", "other": "un bureau gardé en mémoire"},
 {"id": "desk.op.events", "description": "Aide de l'opération desk events", "other": "liste les évènements d'un agenda"},
 {"id": "desk.op.put", "description": "Aide de l'opération desk put", "other": "ajoute un évènement à un agenda"},
 {"id": "desk.op.invite", "description": "Aide de l'opération desk invite", "other": "invite des invités à un évènement"},
 {"id": "desk.param.account", "description": "Aide du paramètre desk account", "other": "le compte du bureau"},
 {"id": "desk.param.agenda", "description": "Aide du paramètre desk agenda", "other": "l'agenda du bureau"},
 {"id": "desk.param.title", "description": "Aide du paramètre desk title", "other": "le titre de l'évènement"},
 {"id": "desk.param.author", "description": "Aide du paramètre desk author", "other": "l'auteur que signe l'opérateur"},
 {"id": "desk.param.from", "description": "Aide du paramètre desk from", "other": "le début de l'évènement"},
 {"id": "desk.param.to", "description": "Aide du paramètre desk to", "other": "la fin de l'évènement"},
 {"id": "desk.param.zone", "description": "Aide du paramètre desk zone", "other": "le fuseau horaire de l'évènement"},
 {"id": "desk.param.event", "description": "Aide du paramètre desk event", "other": "l'évènement auquel inviter"},
 {"id": "desk.param.emails", "description": "Aide du paramètre desk emails", "other": "les adresses des invités"}
]`
