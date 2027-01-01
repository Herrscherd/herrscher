package usage

import (
	"time"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
)

// Compaction is what one stage of a compaction did, as the host records it once the
// stack has run, failures included. The stages of one run share its Passage, and a
// failed stage carries the note of its error.
type Compaction struct {
	Stage         string                   `json:"stage"`
	Passage       string                   `json:"passage,omitempty"`
	Outcome       contracts.CompactOutcome `json:"outcome"`
	Calls         int                      `json:"calls"`
	Kept          int                      `json:"kept"`
	Truncated     int                      `json:"truncated"`
	Pruned        int                      `json:"pruned"`
	CharsBefore   int                      `json:"charsBefore"`
	CharsAfter    int                      `json:"charsAfter"`
	TokensRemoved int                      `json:"tokensRemoved"`
	Requests      int                      `json:"requests"`
	RequestTokens int                      `json:"requestTokens"`
	Duration      time.Duration            `json:"duration"`
	Note          string                   `json:"note,omitempty"`
}

const (
	maxStageRunes         = 64
	maxCompactionDuration = 24 * time.Hour
)

// CompactionOf is the entry of the ledger for what a stage reports, its name cut and its
// counts held within what a stage can truly have done.
func CompactionOf(stats contracts.CompactStats) *Compaction {
	charsBefore := max(stats.CharsBefore, 0)
	return &Compaction{
		Stage:         BoundedStage(stats.Stage),
		Outcome:       stats.Outcome,
		Calls:         max(stats.Calls, 0),
		Kept:          max(stats.Kept, 0),
		Truncated:     max(stats.Truncated, 0),
		Pruned:        max(stats.Pruned, 0),
		CharsBefore:   charsBefore,
		CharsAfter:    min(max(stats.CharsAfter, 0), charsBefore),
		TokensRemoved: max(stats.TokensRemoved, 0),
		Requests:      max(stats.Requests, 0),
		RequestTokens: max(stats.RequestTokens, 0),
		Duration:      min(max(stats.Duration, 0), maxCompactionDuration),
	}
}

// BoundedStage is the name of a stage cut to the length the ledger keeps.
func BoundedStage(stage string) string {
	if utf8.RuneCountInString(stage) <= maxStageRunes {
		return stage
	}
	return string([]rune(stage)[:maxStageRunes])
}

// StageUsage is what the compactions of one stage did over a period, summed over its runs.
// Sessions counts the sessions where the stage was attempted, and Behind those where the
// backend stage ran after it in the same passage, a backend skipped leaving no mark.
type StageUsage struct {
	Stage         string                           `json:"stage"`
	Runs          int                              `json:"runs"`
	Outcomes      map[contracts.CompactOutcome]int `json:"outcomes,omitempty"`
	Calls         int                              `json:"calls"`
	Kept          int                              `json:"kept"`
	Truncated     int                              `json:"truncated"`
	Pruned        int                              `json:"pruned"`
	CharsBefore   int64                            `json:"charsBefore"`
	CharsAfter    int64                            `json:"charsAfter"`
	TokensRemoved int64                            `json:"tokensRemoved"`
	Requests      int64                            `json:"requests"`
	RequestTokens int64                            `json:"requestTokens"`
	Duration      time.Duration                    `json:"duration"`
	Saved         float64                          `json:"saved,omitempty"`
	UnpricedRuns  int                              `json:"unpricedRuns,omitempty"`
	Sessions      int                              `json:"sessions,omitempty"`
	Behind        int                              `json:"behind,omitempty"`
}

// CharsRemoved is the share of the characters the stage found that it removed, in percent.
func (s StageUsage) CharsRemoved() float64 {
	if s.CharsBefore == 0 {
		return 0
	}
	return float64(s.CharsBefore-s.CharsAfter) / float64(s.CharsBefore) * percentScale
}

// AverageDuration is the mean time one run of the stage took.
func (s StageUsage) AverageDuration() time.Duration {
	if s.Runs == 0 {
		return 0
	}
	return s.Duration / time.Duration(s.Runs)
}

// BehindShare is the part of the sessions where the stage ran and the backend stage had to
// run after it, in percent.
func (s StageUsage) BehindShare() float64 {
	return share(s.Behind, s.Sessions)
}

func share(part, whole int) float64 {
	if whole == 0 {
		return 0
	}
	return float64(part) / float64(whole) * percentScale
}

// LastCompaction is the most recent run of a stage in the ledger.
type LastCompaction struct {
	At      time.Time
	Outcome contracts.CompactOutcome
	Note    string
}

// LastCompactions returns the latest run of each stage among the records, the records of
// the other kinds ignored.
func LastCompactions(records []Record) map[string]LastCompaction {
	return latestRuns(records, anyOutcome)
}

// LastSucceeded returns the latest run of each stage that ended done or short.
func LastSucceeded(records []Record) map[string]LastCompaction {
	return latestRuns(records, succeeded)
}

// LastFailed returns the latest failed run of each stage, with the note of its error.
func LastFailed(records []Record) map[string]LastCompaction {
	return latestRuns(records, failed)
}

func anyOutcome(contracts.CompactOutcome) bool {
	return true
}

func succeeded(outcome contracts.CompactOutcome) bool {
	return outcome == contracts.CompactDone || outcome == contracts.CompactShort
}

func failed(outcome contracts.CompactOutcome) bool {
	return outcome == contracts.CompactFailed
}

func attempted(outcome contracts.CompactOutcome) bool {
	return succeeded(outcome) || failed(outcome)
}

func latestRuns(records []Record, keep func(contracts.CompactOutcome) bool) map[string]LastCompaction {
	last := make(map[string]LastCompaction)
	for index := range records {
		entry := records[index].Compaction
		if entry == nil || !keep(entry.Outcome) {
			continue
		}
		if known, ok := last[entry.Stage]; ok && known.At.After(records[index].Time) {
			continue
		}
		last[entry.Stage] = LastCompaction{At: records[index].Time, Outcome: entry.Outcome, Note: entry.Note}
	}
	return last
}

func stageUsages(records []Record, since time.Time, key AccountKey) []StageUsage {
	kept := keptCompactions(records, since, key)
	var order []string
	stages := make(map[string]StageUsage)
	for _, record := range kept {
		entry := record.Compaction
		stage, ok := stages[entry.Stage]
		if !ok {
			stage = StageUsage{Stage: entry.Stage, Outcomes: make(map[contracts.CompactOutcome]int)}
			order = append(order, entry.Stage)
		}
		stages[entry.Stage] = stage.add(record)
	}
	behind := behindTallies(kept)
	out := make([]StageUsage, 0, len(order))
	for _, name := range order {
		stage := stages[name]
		stage.Sessions = len(behind[name].sessions)
		stage.Behind = len(behind[name].behind)
		out = append(out, stage)
	}
	return out
}

func keptCompactions(records []Record, since time.Time, key AccountKey) []*Record {
	kept := make([]*Record, 0, len(records))
	for index := range records {
		record := &records[index]
		if record.Compaction != nil && !record.Time.Before(since) && key.Matches(record.Vendor, record.Account) {
			kept = append(kept, record)
		}
	}
	return kept
}

func (s StageUsage) add(record *Record) StageUsage {
	entry := record.Compaction
	s.Runs++
	s.Outcomes[entry.Outcome]++
	s.Calls += entry.Calls
	s.Kept += entry.Kept
	s.Truncated += entry.Truncated
	s.Pruned += entry.Pruned
	s.CharsBefore += int64(entry.CharsBefore)
	s.CharsAfter += int64(entry.CharsAfter)
	s.TokensRemoved += int64(entry.TokensRemoved)
	s.Requests += int64(entry.Requests)
	s.RequestTokens += int64(entry.RequestTokens)
	s.Duration += entry.Duration
	s.Saved += record.Saved
	if record.Unpriced {
		s.UnpricedRuns++
	}
	return s
}

type passage struct {
	session string
	id      string
}

type behindTally struct {
	sessions map[string]bool
	behind   map[string]bool
}

func behindTallies(kept []*Record) map[string]behindTally {
	backendRan := backendPassages(kept)
	tallies := make(map[string]behindTally)
	for _, record := range kept {
		entry := record.Compaction
		if entry.Stage == backend.CompactStageBackend || !attempted(entry.Outcome) {
			continue
		}
		tally, ok := tallies[entry.Stage]
		if !ok {
			tally = behindTally{sessions: make(map[string]bool), behind: make(map[string]bool)}
			tallies[entry.Stage] = tally
		}
		tally.sessions[record.Session] = true
		if where := passageOf(record); where.id != "" && backendRan[where] {
			tally.behind[record.Session] = true
		}
	}
	return tallies
}

func backendPassages(kept []*Record) map[passage]bool {
	ran := make(map[passage]bool)
	for _, record := range kept {
		entry := record.Compaction
		if entry.Stage == backend.CompactStageBackend && entry.Outcome != contracts.CompactSkipped && entry.Passage != "" {
			ran[passageOf(record)] = true
		}
	}
	return ran
}

func passageOf(record *Record) passage {
	return passage{session: record.Session, id: record.Compaction.Passage}
}
