package instance

// Record is what the state of a daemon says of its instance: the id it recorded, empty for none yet, the path of the state, and whether sessions live under the id.
type Record struct {
	ID    string
	Path  string
	InUse bool
}

// Store is the state that holds the id. Keep writes it for good, Adopt only holds it in memory.
type Store interface {
	Recorded() Record
	Keep(id string) error
	Adopt(id string)
}

// Keeper gives a daemon its id and makes sure the id never changes once its state recorded it.
type Keeper struct {
	store     Store
	generated func(id string)
}

// NewKeeper returns the keeper of the id held in store. It calls generated with every id it had to invent, once the id is written.
func NewKeeper(store Store, generated func(id string)) *Keeper {
	return &Keeper{store: store, generated: generated}
}

// Claim returns the id to serve under and what releases it. The id is written only once claim has made sure that no other daemon serves under it.
func (k *Keeper) Claim(request Request, claim func(id string) (func(), error)) (string, func(), error) {
	picked, err := k.pick(request)
	if err != nil {
		return "", nil, err
	}
	release, err := claim(picked.id)
	if err != nil {
		return "", nil, err
	}
	if keepErr := k.keep(picked); keepErr != nil {
		release()
		return "", nil, keepErr
	}
	return picked.id, release, nil
}

// Register returns the id of a process that owns the state, and writes it when the state records none.
func (k *Keeper) Register(request Request) (string, error) {
	picked, err := k.pick(request)
	if err != nil {
		return "", err
	}
	return picked.id, k.keep(picked)
}

// Borrow returns the id of a process that only reads the state: it writes nothing, and refuses with an [UnsetError] rather than invent an id.
func (k *Keeper) Borrow(request Request) (string, error) {
	picked, err := k.pick(request)
	if err != nil {
		return "", err
	}
	switch picked.origin {
	case invented:
		return "", &UnsetError{Path: k.store.Recorded().Path}
	case requested:
		k.store.Adopt(picked.id)
	case recorded:
	}
	return picked.id, nil
}

type origin int

const (
	recorded origin = iota
	requested
	invented
)

type choice struct {
	id     string
	origin origin
}

func (k *Keeper) pick(request Request) (choice, error) {
	record := k.store.Recorded()
	if record.ID != "" && !ValidID(record.ID) {
		return choice{}, &InvalidRecordError{Path: record.Path, Value: record.ID}
	}
	wanted, err := request.resolve()
	switch {
	case err != nil:
		return choice{}, err
	case record.ID == "" && wanted == "":
		return choice{id: generate(), origin: invented}, nil
	case record.ID == "":
		return choice{id: wanted, origin: requested}, nil
	case wanted != "" && wanted != record.ID:
		return choice{}, &MismatchError{Have: record.ID, Want: wanted, InUse: record.InUse, source: request.sourceKey(), remedy: request.remedyKey()}
	}
	return choice{id: record.ID, origin: recorded}, nil
}

func (k *Keeper) keep(picked choice) error {
	if picked.origin == recorded {
		return nil
	}
	if err := k.store.Keep(picked.id); err != nil {
		return &RecordError{Err: err}
	}
	if picked.origin == invented {
		k.generated(picked.id)
	}
	return nil
}
