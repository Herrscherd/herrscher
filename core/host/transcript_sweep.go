package host

import (
	"os"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

func sweepTranscriptStaging(partDir string) {
	obs.LogCleanup(sweepDirStaging(state.TranscriptsDir(partDir), state.TranscriptSuffix))
}

func sweepDirStaging(dir, suffix string) error {
	return atomicfile.WithRoot(dir, func(root *os.Root) error {
		return atomicfile.SweepDirIn(root, suffix)
	})
}
