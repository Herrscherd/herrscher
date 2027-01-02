package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	catalogSuffix     = "s.json"
	catalogLockSuffix = "s.lock"
	journalDir        = "journal"
	catalogVersion    = 1
	versionKey        = "version"
	dirMode           = os.FileMode(0o700)
	fileMode          = os.FileMode(0o600)
)

// NotFoundError reports an instance the catalogue does not hold.
type NotFoundError struct {
	Family string
	Name   string
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("no %s named %q (see `%s list`)", e.Family, e.Name, e.Family)
}

// ExistsError reports an add under a name the catalogue already holds, or,
// when Kept, that the connector's own files already hold.
type ExistsError struct {
	Family string
	Kept   bool
}

func (e *ExistsError) Error() string {
	if e.Kept {
		return fmt.Sprintf("the connector's own files already hold a %s of that name", e.Family)
	}
	return fmt.Sprintf("a %s of that name already exists: remove it first", e.Family)
}

// UnknownVersionError reports a catalogue written by a newer herrscher.
type UnknownVersionError struct {
	File    string
	Version int
}

func (e *UnknownVersionError) Error() string {
	return fmt.Sprintf("%s has version %d, which this herrscher does not read", e.File, e.Version)
}

// Catalog is the directory that holds the instances of one family for one
// daemon: the catalogue <family>s.json, the secrets, the journal, and the
// files the connector keeps itself.
type Catalog struct {
	dir      string
	vaultDir string
	family   string
}

// Open names the catalogue of family kept beside the state of a daemon in partDir, whose secrets live in the vault of partDir. Nothing is read or created until it is used.
func Open(partDir, family string) Catalog {
	return Catalog{dir: DirOf(partDir, family), vaultDir: partDir, family: family}
}

// DirOf is the directory of the catalogue of family beside the state of a daemon kept in partDir: <family>s.
func DirOf(partDir, family string) string {
	return filepath.Join(partDir, family+"s")
}

// Dir is the directory of the catalogue, which the connector also keeps its own files in.
func (c Catalog) Dir() string { return c.dir }

// Family is the family of the catalogue.
func (c Catalog) Family() string { return c.family }

// Journal is the journal of the catalogue.
func (c Catalog) Journal() Journal {
	return Journal{dir: filepath.Join(c.dir, journalDir), family: c.family}
}

// Ensure creates the directory, readable by its owner alone.
func (c Catalog) Ensure() error {
	return ensureDir(c.file())
}

func (c Catalog) fileName() string { return c.family + catalogSuffix }

func (c Catalog) file() string { return filepath.Join(c.dir, c.fileName()) }

// Load reads every instance. A catalogue never written holds none.
func (c Catalog) Load() ([]Instance, error) {
	raw, err := os.ReadFile(c.file())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return c.parse(raw)
}

func (c Catalog) parse(raw []byte) ([]Instance, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(c.file()), err)
	}
	var version int
	if err := json.Unmarshal(doc[versionKey], &version); err != nil || version != catalogVersion {
		return nil, &UnknownVersionError{File: filepath.Base(c.file()), Version: version}
	}
	var instances []Instance
	if listed, held := doc[c.family+"s"]; held {
		if err := json.Unmarshal(listed, &instances); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(c.file()), err)
		}
	}
	return instances, nil
}

func (c Catalog) document(instances []Instance) ([]byte, error) {
	listed, err := json.MarshalIndent(instances, "  ", "  ")
	if err != nil {
		return nil, err
	}
	key, err := json.Marshal(c.family + "s")
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, "{\n  %q: %d,\n  %s: %s\n}\n", versionKey, catalogVersion, key, listed), nil
}

// Find reads one instance.
func (c Catalog) Find(name string) (Instance, error) {
	all, err := c.Load()
	if err != nil {
		return Instance{}, err
	}
	index := slices.IndexFunc(all, func(i Instance) bool { return i.Name == name })
	if index < 0 {
		return Instance{}, &NotFoundError{Family: c.family, Name: name}
	}
	return all[index], nil
}

// Add records a new instance, its secrets first and the instance after
// them, so a failure between the two leaves secrets no instance names, never
// an instance without its secrets. sole is the one secret its kind stores,
// empty when it stores several or none.
func (c Catalog) Add(ctx context.Context, instance Instance, secrets map[string]string, sole string) error {
	return c.edit(ctx, func(all []Instance) ([]Instance, error) {
		if slices.ContainsFunc(all, func(i Instance) bool { return i.Name == instance.Name }) {
			return nil, &ExistsError{Family: c.family}
		}
		if len(secrets) > 0 {
			if err := c.storeSecrets(ctx, instance.Name, secrets, sole); err != nil {
				return nil, err
			}
		}
		return append(all, instance), nil
	})
}

// Update changes one instance in place.
func (c Catalog) Update(ctx context.Context, name string, change func(*Instance) error) error {
	return c.edit(ctx, func(all []Instance) ([]Instance, error) {
		index := slices.IndexFunc(all, func(i Instance) bool { return i.Name == name })
		if index < 0 {
			return nil, &NotFoundError{Family: c.family, Name: name}
		}
		if err := change(&all[index]); err != nil {
			return nil, err
		}
		return all, nil
	})
}

// Remove drops one instance from the catalogue, then its secrets. A failure
// between the two leaves secrets no instance names, which are ignored and
// replaced by the next add of that name; it never leaves an instance without
// its secrets.
func (c Catalog) Remove(ctx context.Context, name string) error {
	return c.edit(ctx, func(all []Instance) ([]Instance, error) {
		index := slices.IndexFunc(all, func(i Instance) bool { return i.Name == name })
		if index < 0 {
			return nil, &NotFoundError{Family: c.family, Name: name}
		}
		return slices.Delete(all, index, index+1), nil
	}, func() error { return c.forgetSecret(ctx, name) })
}

func ensureDir(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	return errors.Join(root.Chmod(".", dirMode), root.Close())
}

func (c Catalog) hold(ctx context.Context) (*os.Root, func(), error) {
	if err := c.Ensure(); err != nil {
		return nil, nil, err
	}
	return lockDirIn(ctx, c.dir, c.family+catalogLockSuffix)
}

func (c Catalog) edit(ctx context.Context, change func([]Instance) ([]Instance, error), committed ...func() error) error {
	root, release, err := c.hold(ctx)
	if err != nil {
		return err
	}
	defer release()
	all, err := c.Load()
	if err != nil {
		return err
	}
	changed, err := change(all)
	if err != nil {
		return err
	}
	raw, err := c.document(changed)
	if err != nil {
		return err
	}
	if err := atomicfile.WriteIn(root, c.fileName(), raw, fileMode); err != nil {
		return err
	}
	for _, after := range committed {
		if err := after(); err != nil {
			return err
		}
	}
	return nil
}
