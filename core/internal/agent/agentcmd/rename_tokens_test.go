package agentcmd_test

import (
	"context"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

type memoryTokens struct {
	values map[string]string
}

func (m *memoryTokens) Keys(context.Context) ([]string, error) {
	keys := make([]string, 0, len(m.values))
	for key := range m.values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys, nil
}

func (m *memoryTokens) Values(_ context.Context, keys []string) (map[string]string, error) {
	held := make(map[string]string)
	for _, key := range keys {
		if value, found := m.values[key]; found {
			held[key] = value
		}
	}
	return held, nil
}

func (m *memoryTokens) Exchange(_ context.Context, moves []agent.KeyMove) error {
	for _, move := range moves {
		delete(m.values, move.From)
		m.values[move.To] = move.Value
	}
	return nil
}
