package trail

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

// EntryOf returns a line of a conversation as the transcript keeps it.
func EntryOf(line record.Line) transcripts.Entry {
	entry := transcripts.Entry{
		Ts:          line.At.Format(time.RFC3339Nano),
		Role:        string(line.Speaker),
		Origin:      line.Origin,
		From:        line.Exchange.From,
		Genre:       line.Exchange.Genre,
		Text:        line.Text,
		Displayed:   line.Displayed,
		TurnID:      line.TurnID,
		Cost:        line.Cost,
		TokensIn:    line.Tokens.In,
		TokensOut:   line.Tokens.Out,
		CacheRead:   line.Tokens.CacheRead,
		CacheCreate: line.Tokens.CacheCreate,
		CtxTokens:   line.Tokens.Context,
		DurMs:       int(line.Took.Milliseconds()),
		Tools:       line.Calls,
		Injected:    line.Injected,
	}
	if line.Interrupted {
		entry.Kind = transcripts.KindTurnInterrupted
	}
	return entry
}
