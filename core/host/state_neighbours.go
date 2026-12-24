package host

import (
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/rtk"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/outbox"
)

const agentsDirName = "agents"

func stateNeighbours(statePath string) []string {
	partDir := filepath.Dir(statePath)
	neighbours := []string{
		statePath,
		filepath.Join(partDir, agentsDirName),
		state.TranscriptsDir(partDir),
		filepath.Dir(state.ParticipantsPath(partDir, "x")),
		usageDir(partDir),
		filepath.Dir(rtk.CondensedDir(partDir, "x")),
		filepath.Join(partDir, modelcatalog.CacheName),
		filepath.Join(partDir, filepath.Base(config.DefaultPath())),
	}
	if root, err := outbox.Root(statePath); err == nil {
		neighbours = append(neighbours, root)
	}
	return neighbours
}
