package connectors

import (
	"maps"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// AllAgents is the agent name that sets the default access of an instance.
const AllAgents = "*"

// ErrOutsideFolders reports a path that sits in none of the folders an instance exposes.
var ErrOutsideFolders = localized.NewSentinel(clitext.HostFaultConnectorOutsideFolders, "the path sits in none of the folders this instance exposes")

// Instance is one instance of the catalogue: its kind, the folders it exposes,
// the access each agent holds and its non-secret settings. Default is the
// access of an agent the instance does not name, and of a session that runs no
// agent. The folders are the scopes of the connector.
type Instance struct {
	Name                  string            `json:"name"`
	Kind                  string            `json:"kind"`
	Folders               []string          `json:"folders,omitempty"`
	Default               Access            `json:"default"`
	Agents                map[string]Access `json:"agents,omitempty"`
	Settings              map[string]string `json:"settings,omitempty"`
	RevocationUnconfirmed bool              `json:"revocation_unconfirmed,omitempty"`
}

// AccessOf is the access the agent holds on the instance.
func (i Instance) AccessOf(agent string) Access {
	if held, ok := i.Agents[agent]; ok && agent != "" {
		return held
	}
	return i.Default
}

func (i Instance) renamedAgent(name, newName string) (Instance, bool) {
	held, named := i.Agents[name]
	_, taken := i.Agents[newName]
	if !named && !taken {
		return i, false
	}
	agents := maps.Clone(i.Agents)
	delete(agents, name)
	delete(agents, newName)
	if named {
		agents[newName] = held
	}
	i.Agents = agents
	return i, true
}

// WithAccess is the instance with the access of one agent set, or the default when agent is AllAgents.
func (i Instance) WithAccess(agent string, access Access) Instance {
	if agent == AllAgents {
		i.Default = access
		return i
	}
	agents := make(map[string]Access, len(i.Agents)+1)
	maps.Copy(agents, i.Agents)
	agents[agent] = access
	i.Agents = agents
	return i
}

// ExposedFolders parses the folders the instance exposes. An empty list exposes the whole instance.
func (i Instance) ExposedFolders() ([]connector.ScopedPath, error) {
	folders := make([]connector.ScopedPath, 0, len(i.Folders))
	for _, raw := range i.Folders {
		folder, err := connector.ParseScopedPath(raw)
		if err != nil {
			return nil, err
		}
		if !folder.IsRoot() {
			folders = append(folders, folder)
		}
	}
	return folders, nil
}

// Exposes reports whether path sits inside one of the exposed folders.
func (i Instance) Exposes(path connector.ScopedPath) (bool, error) {
	folders, err := i.ExposedFolders()
	if err != nil {
		return false, err
	}
	if len(folders) == 0 {
		return true, nil
	}
	return slices.ContainsFunc(folders, path.Within), nil
}

func (i Instance) config(dir string) (connector.Config, error) {
	name, err := contracts.ParseConnectorName(i.Name)
	if err != nil {
		return connector.Config{}, err
	}
	return connector.Config{Instance: name, Kind: i.Kind, Settings: contracts.PluginConfig{Settings: maps.Clone(i.Settings)}, Dir: dir}, nil
}

// ParseFolders reads a comma separated list of folders to expose, each a
// checked path; empty fields and the root are left out, so an empty list
// exposes the whole instance.
func ParseFolders(raw string) ([]string, error) {
	var folders []string
	for field := range strings.SplitSeq(raw, ",") {
		trimmed := strings.TrimSpace(field)
		if trimmed == "" {
			continue
		}
		folder, err := connector.ParseScopedPath(trimmed)
		if err != nil {
			return nil, err
		}
		if !folder.IsRoot() {
			folders = append(folders, folder.String())
		}
	}
	return folders, nil
}

// Listing is an instance as the list verb shows it: its kind, its folders and
// the access of the agents, never a setting.
type Listing struct {
	Name             string            `json:"name"`
	Kind             string            `json:"kind"`
	Folders          []string          `json:"folders,omitempty"`
	Default          Access            `json:"default"`
	Agents           map[string]Access `json:"agents,omitempty"`
	NeedsReconnect   bool              `json:"needs_reconnect,omitempty"`
	TokensUnreadable bool              `json:"tokens_unreadable,omitempty"`
}

// FolderList renders the exposed folders for a listing.
func (l Listing) FolderList() string {
	if len(l.Folders) == 0 {
		return "/"
	}
	return strings.Join(l.Folders, ", ")
}
