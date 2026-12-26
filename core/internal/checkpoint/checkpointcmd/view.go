package checkpointcmd

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
)

const clockLayout = "15:04"

type fileView struct {
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

type pointView struct {
	Index        int        `json:"index"`
	At           string     `json:"at"`
	Turn         string     `json:"turn"`
	Text         string     `json:"text"`
	Conversation string     `json:"conversation"`
	Files        []fileView `json:"files"`
}

func viewsOf(points []rewind.Point) []pointView {
	views := make([]pointView, 0, len(points))
	for _, point := range points {
		files := make([]fileView, 0, len(point.Changes))
		for _, change := range point.Changes {
			files = append(files, fileView{Path: change.Path, Added: change.Added, Removed: change.Removed})
		}
		views = append(views, pointView{
			Index:        point.Index,
			At:           point.At.Local().Format(clockLayout),
			Turn:         point.Turn,
			Text:         point.Text,
			Conversation: point.Conversation,
			Files:        files,
		})
	}
	return views
}

type listing struct {
	views    []pointView
	language i18n.Language
}

func (l listing) MarshalJSON() ([]byte, error) {
	return json.Marshal(l.views)
}

func (l listing) RenderText(messages *clitext.Messages, _ i18n.Language) (string, error) {
	if len(l.views) == 0 {
		return messages.Text(l.language, clitext.HostCheckpointNone, nil)
	}
	var text strings.Builder
	for _, view := range l.views {
		fmt.Fprintf(&text, "%d  %s  %s\n", view.Index, view.At, view.Text)
		for _, file := range view.Files {
			fmt.Fprintf(&text, "      %s  +%d -%d\n", file.Path, file.Added, file.Removed)
		}
	}
	return strings.TrimRight(text.String(), "\n"), nil
}

type forked struct {
	Checkpoint int    `json:"checkpoint"`
	From       string `json:"from"`
	Name       string `json:"name"`
}

func (f forked) RenderText(_ *clitext.Messages, _ i18n.Language) (string, error) {
	return f.Name, nil
}
