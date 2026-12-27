package connectorcmd

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// Mounted are the commands of the connector families the registry took. A nil Mounted holds none.
type Mounted struct {
	byFamily map[string]*Commands
}

// Mount adds the commands of each family to reg. It logs and leaves out, whole, a family whose words make no command or are taken.
func Mount(reg *cli.Registry, families []Needs) *Mounted {
	ordered := slices.SortedFunc(slices.Values(families), func(one, other Needs) int {
		return strings.Compare(one.Service.Connector().Family(), other.Service.Connector().Family())
	})
	mounted := &Mounted{byFamily: make(map[string]*Commands, len(ordered))}
	for index := range ordered {
		family := ordered[index].Service.Connector().Family()
		commands, err := mountOne(reg, ordered[index])
		if err != nil {
			slog.Warn("a connector plugin was refused", "family", family, "err", err)
			continue
		}
		mounted.byFamily[family] = commands
	}
	return mounted
}

func mountOne(reg *cli.Registry, needs Needs) (*Commands, error) {
	commands, err := New(needs)
	if err != nil {
		return nil, err
	}
	if refused := reg.Mount(contracts.Native(), commands.Node()); refused != nil {
		return nil, refused
	}
	reg.MarkCatalogFamily(commands.family)
	return commands, nil
}

// Has reports whether the commands of family are mounted.
func (m *Mounted) Has(family string) bool {
	if m == nil {
		return false
	}
	_, found := m.byFamily[family]
	return found
}

func (m *Mounted) owner(path []string) (*Commands, bool) {
	if len(path) == 0 || !m.Has(path[0]) {
		return nil, false
	}
	commands := m.byFamily[path[0]]
	owned := commands.Owns(path)
	return commands, owned
}

// Subject names what a call at path acts on, and false when path is none of these commands.
func (m *Mounted) Subject(path []string, input contracts.Input) (string, bool) {
	commands, owned := m.owner(path)
	if !owned {
		return "", false
	}
	return commands.Subject(path, input)
}

// Guard refuses a call of session as Commands.Guard does, and reports whether path is one of these commands.
func (m *Mounted) Guard(ctx context.Context, session string, path []string, input contracts.Input, args []string) (bool, error) {
	commands, owned := m.owner(path)
	if !owned {
		return false, nil
	}
	return true, commands.Guard(ctx, session, path, input, args)
}

// ReservedFamilies names the words no connector can take: the native families, and the words the client reads outside the tree.
func ReservedFamilies() []string {
	return append(clitext.CommandFamilies(), "bridge", "help", "install", "plugin-host", "serve", "update", "version")
}
