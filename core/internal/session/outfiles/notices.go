package outfiles

import (
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const (
	nameSeparator   = ", "
	noticeSeparator = "\n\n"
)

// Notices words what a reader must know of the files that a reply does not carry. Text renders a line in
// the language of the session.
type Notices struct {
	Text func(key clitext.Key, params clitext.Params) string
}

// Failed names files that a gateway did not take.
func (n Notices) Failed(files []contracts.OutboundFile) string {
	return n.Text(clitext.OutboundFailed, clitext.Params{clitext.ParamNames: n.names(namesOf(files))})
}

// Missing returns what to say of the files that a reply comes without: the refused ones, and the others
// where carried is false.
func (n Notices) Missing(files contracts.TurnFilesEvent, carried bool) []string {
	var notices []string
	if len(files.Refused) > 0 {
		notices = append(notices, n.Text(clitext.OutboundRefused, clitext.Params{clitext.ParamNames: n.names(files.Refused)}))
	}
	if !carried && len(files.Files) > 0 {
		notices = append(notices, n.Text(clitext.OutboundUnsent, clitext.Params{clitext.ParamNames: n.names(namesOf(files.Files))}))
	}
	return notices
}

// Elsewhere returns what to say of the files of a reply that is shown in no conversation of the session.
func (n Notices) Elsewhere(files contracts.TurnFilesEvent) []string {
	names := append(namesOf(files.Files), files.Refused...)
	if len(names) == 0 {
		return nil
	}
	return []string{n.Text(clitext.OutboundElsewhere, clitext.Params{clitext.ParamNames: n.names(names)})}
}

// Under returns event with notices below its text.
func Under(event contracts.Event, notices []string) contracts.Event {
	reply, isReply := event.Body.(contracts.ReplyEvent)
	if len(notices) == 0 || !isReply {
		return event
	}
	reply.Text = strings.TrimSpace(reply.Text + noticeSeparator + strings.Join(notices, noticeSeparator))
	event.Body = reply
	return event
}

func (n Notices) names(names []string) string {
	labelled := make([]string, 0, len(names))
	for _, name := range names {
		if name == "" {
			name = n.Text(clitext.OutboundUnnamed, nil)
		}
		labelled = append(labelled, name)
	}
	return strings.Join(labelled, nameSeparator)
}

func namesOf(files []contracts.OutboundFile) []string {
	names := make([]string, 0, len(files))
	for _, file := range files {
		names = append(names, file.Name)
	}
	return names
}
