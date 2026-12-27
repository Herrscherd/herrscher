package noticecmd

import (
	"encoding/json"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/noticefeed"
)

type entry struct {
	Session string                 `json:"session"`
	At      string                 `json:"at"`
	Notice  *contracts.Notice      `json:"notice,omitempty"`
	Summary *contracts.TurnSummary `json:"summary,omitempty"`
}

func entryOf(announced noticefeed.Announcement) entry {
	return entry{
		Session: announced.Session,
		At:      announced.At.UTC().Format(time.RFC3339),
		Notice:  announced.Notice,
		Summary: announced.Summary,
	}
}

type listing struct {
	entries []entry
}

func (l listing) MarshalJSON() ([]byte, error) {
	if l.entries == nil {
		return []byte("[]"), nil
	}
	return json.Marshal(l.entries)
}

func (l listing) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	text := messages.For(lang)
	if len(l.entries) == 0 {
		return text.Text(clitext.NoticeListEmpty, nil), nil
	}
	rows := make([]string, 0, len(l.entries))
	for _, listed := range l.entries {
		rows = append(rows, listed.row(text, lang))
	}
	return strings.Join(rows, "\n"), nil
}

func (e entry) row(text *clitext.Translator, lang i18n.Language) string {
	if e.Summary != nil {
		return text.Text(clitext.NoticeListTurn, clitext.Params{
			clitext.ParamWhen:        e.At,
			clitext.ParamName:        e.Session,
			clitext.ParamNoticeFiles: filesText(text, e.Summary.Files),
			clitext.ParamDuration:    durationOf(e.Summary.DurationMs),
			clitext.ParamNoticeReady: readyText(text, e.Summary.ReadyToPush),
		})
	}
	return text.Text(clitext.NoticeListRow, clitext.Params{
		clitext.ParamWhen:   e.At,
		clitext.ParamName:   e.Session,
		clitext.ParamNotice: clitext.RenderNotice(lang, *e.Notice),
	})
}

func filesText(text *clitext.Translator, files *int) string {
	if files == nil {
		return text.Text(clitext.NoticeTurnFilesUnknown, nil)
	}
	return text.Text(clitext.NoticeTurnFiles, clitext.Params{clitext.ParamCount: *files})
}

func readyText(text *clitext.Translator, ready bool) string {
	if ready {
		return text.Text(clitext.NoticeTurnReady, nil)
	}
	return text.Text(clitext.NoticeTurnNotReady, nil)
}

func durationOf(millis *int64) int64 {
	if millis == nil {
		return 0
	}
	return *millis
}
