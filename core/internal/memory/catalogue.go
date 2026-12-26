// Package memory holds what the sessions learned and how often each memory is recalled.
package memory

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// AgentPrefix starts the key of every node an agent owns.
const AgentPrefix = "agents/"

const (
	projectPrefix = "projects/"
	excerptRunes  = 120
)

// Scope says who a memory belongs to.
type Scope string

// The owners of a memory.
const (
	ScopeAgent   Scope = "agent"
	ScopeProject Scope = "project"
)

// Kinds returns the node kinds that are memories.
func Kinds() []contracts.NodeKind {
	return []contracts.NodeKind{
		contracts.KindOrganization, contracts.KindProject, contracts.KindRepo,
		contracts.KindServer, contracts.KindArchitecture, contracts.KindProduction,
		contracts.KindSession, contracts.KindDecision, contracts.KindUser,
		contracts.KindAgent, contracts.KindDomain,
	}
}

// IsKind reports whether nodes of kind are memories.
func IsKind(kind contracts.NodeKind) bool {
	return slices.Contains(Kinds(), kind)
}

// Entry is one memory of the catalogue.
type Entry struct {
	Key   string
	Scope Scope
	Title string
	Date  string
}

// Catalogue returns the memories of an agent or a project among nodes, sorted by key.
func Catalogue(nodes []contracts.Node) []Entry {
	entries := make([]Entry, 0, len(nodes))
	for index := range nodes {
		node := &nodes[index]
		scope, ok := scopeOf(node.Key)
		if !ok || !IsKind(node.Kind) {
			continue
		}
		entries = append(entries, Entry{Key: node.Key, Scope: scope, Title: titleOf(node), Date: node.Meta[contracts.MetaLastSeen]})
	}
	slices.SortFunc(entries, func(left, right Entry) int {
		return cmp.Compare(left.Key, right.Key)
	})
	return entries
}

// CountOfAgent returns how many memories of held belong to the agent called name.
func CountOfAgent(ctx context.Context, held contracts.Memory, name string) (int, error) {
	nodes, err := held.Search(ctx, contracts.Query{Kinds: Kinds()})
	if err != nil {
		return 0, err
	}
	own, count := AgentPrefix+name, 0
	for _, entry := range Catalogue(nodes) {
		if entry.Key == own || strings.HasPrefix(entry.Key, own+"/") {
			count++
		}
	}
	return count, nil
}

func scopeOf(key string) (Scope, bool) {
	switch {
	case strings.HasPrefix(key, AgentPrefix):
		return ScopeAgent, true
	case strings.HasPrefix(key, projectPrefix):
		return ScopeProject, true
	}
	return "", false
}

func titleOf(node *contracts.Node) string {
	if node.Title != "" {
		return node.Title
	}
	return excerptOf(node.Body)
}

func excerptOf(body string) string {
	excerpt := make([]rune, 0, excerptRunes)
	pendingSpace := false
	for _, character := range body {
		if len(excerpt) == excerptRunes {
			break
		}
		if unicode.IsSpace(character) {
			pendingSpace = len(excerpt) > 0
			continue
		}
		if pendingSpace {
			excerpt = append(excerpt, ' ')
			pendingSpace = false
		}
		if len(excerpt) < excerptRunes {
			excerpt = append(excerpt, character)
		}
	}
	return string(excerpt)
}
