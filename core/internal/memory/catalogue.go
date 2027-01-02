// Package memory holds what the sessions learned and how often each memory is recalled.
package memory

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/Herrscherd/herrscher-contracts/memory"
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
func Kinds() []memory.NodeKind {
	return []memory.NodeKind{
		memory.KindOrganization, memory.KindProject, memory.KindRepo,
		memory.KindServer, memory.KindArchitecture, memory.KindProduction,
		memory.KindSession, memory.KindDecision, memory.KindUser,
		memory.KindAgent, memory.KindDomain,
	}
}

// IsKind reports whether nodes of kind are memories.
func IsKind(kind memory.NodeKind) bool {
	return slices.Contains(Kinds(), kind)
}

// Entry is one memory of the catalogue.
type Entry struct {
	Key     string
	Scope   Scope
	Kind    memory.NodeKind
	Title   string
	Summary string
	Date    string
}

// Catalogue returns the memories of an agent or a project among nodes, sorted by key.
func Catalogue(nodes []memory.Node) []Entry {
	entries := make([]Entry, 0, len(nodes))
	for index := range nodes {
		node := &nodes[index]
		scope, ok := scopeOf(node.Key)
		if !ok || !IsKind(node.Kind) {
			continue
		}
		entries = append(entries, Entry{Key: node.Key, Scope: scope, Kind: node.Kind, Title: titleOf(node), Summary: summaryOf(node), Date: node.Meta[memory.MetaLastSeen]})
	}
	slices.SortFunc(entries, func(left, right Entry) int {
		return cmp.Compare(left.Key, right.Key)
	})
	return entries
}

// CountOfAgent returns how many memories of held belong to the agent called name.
func CountOfAgent(ctx context.Context, held memory.Memory, name string) (int, error) {
	nodes, err := held.Search(ctx, memory.Query{Kinds: Kinds()})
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

func titleOf(node *memory.Node) string {
	if node.Title != "" {
		return node.Title
	}
	return excerptOf(node.Body)
}

func summaryOf(node *memory.Node) string {
	summary := excerptOf(bodyUnderTitle(node))
	if summary == titleOf(node) {
		return ""
	}
	return summary
}

func bodyUnderTitle(node *memory.Node) string {
	first, rest, _ := strings.Cut(node.Body, "\n")
	heading := strings.TrimSpace(first)
	if node.Title != "" && strings.HasPrefix(heading, "#") && strings.TrimSpace(strings.TrimLeft(heading, "#")) == strings.TrimSpace(node.Title) {
		return rest
	}
	return node.Body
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
