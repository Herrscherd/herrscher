package connectors

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

// AgentRenamer moves the access an agent holds on the instances of every family beside the state of PartDir.
type AgentRenamer struct {
	PartDir  string
	Families func() []string
}

// RenameAgent gives the access of agent name to newName in every family, in one write per family. When a family cannot be written, the families already written go back to the content they had, and the error says so.
func (r AgentRenamer) RenameAgent(ctx context.Context, name, newName string) error {
	if r.Families == nil {
		return nil
	}
	var written []snapshot
	for _, family := range r.Families() {
		taken, err := Open(r.PartDir, family).renameAgent(ctx, name, newName)
		if err != nil {
			return errors.Join(err, restoreAll(ctx, written))
		}
		if taken.changed {
			written = append(written, taken)
		}
	}
	return nil
}

func restoreAll(ctx context.Context, written []snapshot) error {
	recovering := context.WithoutCancel(ctx)
	var failures []error
	for _, before := range written {
		if err := before.restore(recovering); err != nil {
			failures = append(failures, fmt.Errorf("restore %s: %w", before.catalog.family, err))
		}
	}
	return errors.Join(failures...)
}

type snapshot struct {
	catalog Catalog
	before  []byte
	changed bool
}

func (s snapshot) restore(ctx context.Context) error {
	root, release, err := s.catalog.hold(ctx)
	if err != nil {
		return err
	}
	defer release()
	return atomicfile.WriteIn(root, s.catalog.fileName(), s.before, fileMode)
}

func (c Catalog) renameAgent(ctx context.Context, name, newName string) (snapshot, error) {
	none := snapshot{catalog: c}
	if name == AllAgents || newName == AllAgents || name == newName {
		return none, nil
	}
	if _, err := os.Stat(c.dir); errors.Is(err, fs.ErrNotExist) {
		return none, nil
	}
	root, release, err := c.hold(ctx)
	if err != nil {
		return none, err
	}
	defer release()
	before, err := os.ReadFile(c.file())
	if errors.Is(err, fs.ErrNotExist) {
		return none, nil
	}
	if err != nil {
		return none, err
	}
	instances, err := c.parse(before)
	if err != nil {
		return none, err
	}
	renamed, changed := renamedInstances(instances, name, newName)
	if !changed {
		return none, nil
	}
	raw, err := c.document(renamed)
	if err != nil {
		return none, err
	}
	if err := atomicfile.WriteIn(root, c.fileName(), raw, fileMode); err != nil {
		return none, err
	}
	return snapshot{catalog: c, before: before, changed: true}, nil
}

func renamedInstances(instances []Instance, name, newName string) ([]Instance, bool) {
	renamed := make([]Instance, 0, len(instances))
	changed := false
	for _, instance := range instances {
		next, moved := instance.renamedAgent(name, newName)
		changed = changed || moved
		renamed = append(renamed, next)
	}
	return renamed, changed
}
