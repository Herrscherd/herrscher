package compaction

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const (
	fellBackNote       = "compaction.fell_back"
	unknownFailureNote = "compaction.unknown_failure"
	failureNotePrefix  = "compaction."
)

// StageRun is one stage of a compaction that ran. Note classes why it failed, and is empty otherwise.
type StageRun struct {
	Stats contracts.CompactStats
	Note  string
}

type stageNotes map[string]string

func (n stageNotes) fail(stage string, err error) {
	if err == nil {
		return
	}
	n[stage] = failureClass(err)
}

func (n stageNotes) runs(stats []contracts.CompactStats) []StageRun {
	runs := make([]StageRun, 0, len(stats))
	for index := range stats {
		run := StageRun{Stats: stats[index]}
		if run.Stats.Outcome == contracts.CompactFailed {
			run.Note = n.noteOf(run.Stats.Stage)
		}
		runs = append(runs, run)
	}
	return runs
}

func (n stageNotes) noteOf(stage string) string {
	if class := n[stage]; class != "" {
		return class
	}
	return fellBackNote
}

func failureClass(err error) string {
	if reason, known := knownReason(err); known {
		return failureNotePrefix + string(reason)
	}
	return unknownFailureNote
}

// NoteKey returns the text of a note, unless this version does not know it.
func NoteKey(class string) (clitext.Key, bool) {
	switch class {
	case "compaction.bridge_gone":
		return clitext.HostFaultBridgeGone, true
	case "compaction.no_compactor_factory":
		return clitext.HealthNoteNoFactory, true
	case "compaction.nil_compactor":
		return clitext.HealthNoteNilCompactor, true
	case "compaction.no_compactor_plugin":
		return clitext.HostFaultNoCompactorPlugin, true
	case "compaction.no_history_port":
		return clitext.HealthNoteNoHistory, true
	case "compaction.history_timeout":
		return clitext.HostFaultHistoryTimeout, true
	case "compaction.compaction_timeout":
		return clitext.HostFaultCompactionTimeout, true
	case "compaction.turn_queue_full":
		return clitext.HealthNoteCompactFull, true
	case "compaction.turn_queue_full_after_send":
		return clitext.HealthNoteCompactSent, true
	case "compaction.demux_stopped":
		return clitext.HostFaultDemuxStopped, true
	case "compaction.history_too_large":
		return clitext.HealthNoteHistoryBig, true
	case "compaction.too_many_edits":
		return clitext.HostFaultTooManyEdits, true
	case unknownFailureNote:
		return clitext.HealthNoteUnknown, true
	case fellBackNote:
		return clitext.HealthNoteFellBack, true
	}
	return "", false
}
