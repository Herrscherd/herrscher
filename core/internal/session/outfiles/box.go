// Package outfiles carries the files that the turns of a session send out, from the backend that wrote
// them to the people who read the reply.
package outfiles

import (
	"log/slog"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/outbox"
)

// Needs is what a box relies on: Root is the only directory whose files may leave, and MaxBytes bounds
// each of them.
type Needs struct {
	Root     string
	MaxBytes int64
	Log      *slog.Logger
}

// Box keeps the files of the turns until they are sent or dropped.
type Box struct {
	needs Needs
}

// NewBox returns a box over a directory.
func NewBox(needs Needs) *Box {
	return &Box{needs: needs}
}

// Gather returns the files of a turn once event has announced more of them. A turn has one directory:
// announcing another one drops the files gathered so far.
func (b *Box) Gather(gathered contracts.TurnFilesEvent, event contracts.Event) contracts.TurnFilesEvent {
	announced := b.decode(event)
	switch {
	case announced.Dir == "":
		return gathered
	case gathered.Dir == "":
		return announced
	case gathered.Dir == announced.Dir:
		announced.Files = slices.Concat(gathered.Files, announced.Files)
		announced.Refused = slices.Concat(gathered.Refused, announced.Refused)
		return announced
	default:
		b.needs.Log.Warn("earlier outbound files of the turn dropped", "dir", gathered.Dir)
		b.Drop(gathered)
		return announced
	}
}

// Vet checks the files again just before they leave, and moves those that may not to the refused ones.
func (b *Box) Vet(files contracts.TurnFilesEvent) contracts.TurnFilesEvent {
	if len(files.Files) == 0 {
		return files
	}
	accepted, refusals := outbox.Vet(files.Dir, files.Files, b.needs.MaxBytes)
	for _, refusal := range refusals {
		b.needs.Log.Warn("outbound file refused at delivery, not sent", "file", refusal.Name, "err", refusal.Cause)
		files.Refused = append(files.Refused, refusal.Name)
	}
	files.Files = accepted
	return files
}

// Drop removes the directory of the files of a turn.
func (b *Box) Drop(files contracts.TurnFilesEvent) {
	if files.Dir == "" {
		return
	}
	if err := outbox.Remove(b.needs.Root, files.Dir); err != nil {
		b.needs.Log.Warn("turn outbox not removed", "err", err)
	}
}

func (b *Box) decode(event contracts.Event) contracts.TurnFilesEvent {
	frame, isFrame := event.Body.(contracts.TurnFilesEvent)
	if !isFrame {
		return contracts.TurnFilesEvent{}
	}
	if frame.Dir != "" && !outbox.Owns(b.needs.Root, frame.Dir) {
		b.needs.Log.Warn("outbound files dropped, turn directory outside the outbox", "dir", frame.Dir)
		return contracts.TurnFilesEvent{}
	}
	return frame
}
