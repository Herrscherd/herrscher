package host

import (
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

func sweepTranscriptStaging(partDir string) {
	obs.LogCleanup(atomicfile.SweepDir(transcripts.Dir(partDir), transcripts.Suffix))
}
