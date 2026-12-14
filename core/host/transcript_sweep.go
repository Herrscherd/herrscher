package host

import (
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

func sweepTranscriptStaging(partDir string) {
	logCleanup(atomicfile.SweepDir(state.TranscriptsDir(partDir), state.TranscriptSuffix))
}
