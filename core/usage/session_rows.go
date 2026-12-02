package usage

import (
	"cmp"
	"maps"
	"slices"

	"github.com/Herrscherd/herrscher/core/contextwindow"
)

// TurnSize is an estimated size summed over the turns of a session that carry it: how many
// turns carry a size, and their estimated tokens, at about four bytes per token and not a
// count from the vendor.
type TurnSize struct {
	Turns  int   `json:"turns"`
	Tokens int64 `json:"tokens"`
}

// Injection is what the host wrote into the prompt of a session's turns.
type Injection = TurnSize

// Average is the estimated tokens per turn, false when no turn carries a size.
func (s TurnSize) Average() (float64, bool) {
	if s.Turns == 0 {
		return 0, false
	}
	return float64(s.Tokens) / float64(s.Turns), true
}

// SessionRow is what one session spent during the period: its cost and tokens, the share
// of its input read from the prompt cache as a percentage, what the host injected, and
// what its tools returned.
type SessionRow struct {
	Session    string    `json:"session"`
	Cost       float64   `json:"cost"`
	Tokens     Tokens    `json:"tokens"`
	CacheRatio float64   `json:"cacheRatio"`
	Injection  Injection `json:"injection"`
	Outputs    TurnSize  `json:"outputs"`
}

// ToolRow is what one tool returned during the period: how many of its calls reported a
// size, how many did not, and their estimated tokens.
type ToolRow struct {
	Tool       string `json:"tool"`
	Calls      int    `json:"calls"`
	Unmeasured int    `json:"unmeasured"`
	Tokens     int64  `json:"tokens"`
}

// ToolRows gives each tool that ran during the records its row, most tokens first. The
// rows are not bounded: the JSON lists every tool of the period, and the table shows the
// first ones only.
func ToolRows(records []Record) []ToolRow {
	rows := make(map[string]ToolRow)
	for index := range records {
		for _, output := range records[index].ToolOutputs {
			row := rows[output.Tool]
			row.Tool = output.Tool
			row.Calls += output.Calls
			row.Unmeasured += output.Unmeasured
			row.Tokens += int64(output.Tokens)
			rows[output.Tool] = row
		}
	}
	out := make([]ToolRow, 0, len(rows))
	for _, name := range slices.Sorted(maps.Keys(rows)) {
		out = append(out, rows[name])
	}
	slices.SortStableFunc(out, func(left, right ToolRow) int {
		return cmp.Compare(right.Tokens, left.Tokens)
	})
	return out
}

// SessionRows gives each named session of the records its row, by name, most costly first.
// The records are the herrscher ledger of the period: a compaction and an unnamed record
// carry no row.
func SessionRows(records []Record) []SessionRow {
	rows := make(map[string]SessionRow)
	for index := range records {
		record := &records[index]
		if record.Compaction != nil || record.Session == "" {
			continue
		}
		rows[record.Session] = addToRow(rows[record.Session], record)
	}
	return sortedSessionRows(rows)
}

func addToRow(row SessionRow, record *Record) SessionRow {
	row.Session = record.Session
	row.Cost += record.Cost
	row.Tokens = row.Tokens.plus(recordTokens(*record))
	if record.InjectedMeasured {
		row.Injection.Turns++
		row.Injection.Tokens += record.InjectedTokens
	}
	if tokens, measured := outputSize(record.ToolOutputs); measured > 0 {
		row.Outputs.Turns++
		row.Outputs.Tokens += tokens
	}
	return row
}

func sortedSessionRows(rows map[string]SessionRow) []SessionRow {
	out := make([]SessionRow, 0, len(rows))
	for _, name := range slices.Sorted(maps.Keys(rows)) {
		row := rows[name]
		row.CacheRatio = cacheRatio(row.Tokens)
		out = append(out, row)
	}
	slices.SortStableFunc(out, func(left, right SessionRow) int {
		return cmp.Compare(right.Cost, left.Cost)
	})
	return out
}

func outputSize(outputs []contextwindow.ToolOutput) (int64, int) {
	var tokens int64
	var measured int
	for _, output := range outputs {
		tokens += int64(output.Tokens)
		measured += output.Calls
	}
	return tokens, measured
}

func recordTokens(record Record) Tokens {
	return Tokens{In: record.In, Out: record.Out, CacheRead: record.CacheRead, CacheCreate: record.CacheCreate}
}

func (t Tokens) plus(other Tokens) Tokens {
	return Tokens{In: t.In + other.In, Out: t.Out + other.Out, CacheRead: t.CacheRead + other.CacheRead, CacheCreate: t.CacheCreate + other.CacheCreate}
}
