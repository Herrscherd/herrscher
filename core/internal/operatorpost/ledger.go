// Package operatorpost sends the operator the posts that must not stay behind, and keeps a ledger of them so a run that dies leaves nothing the next one cannot withdraw.
package operatorpost

import (
	"log/slog"
	"os"
	"slices"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrEntryWithoutToken refuses a ledger holding an entry nothing can name, so nothing could remove it.
	ErrEntryWithoutToken = localized.NewSentinel(clitext.HostFaultLedgerWithoutToken, "the ledger of the posts for the operator holds an entry without a token: check its conversations, then remove only that entry. Removing the whole file also forgets the sign in links still waiting to be withdrawn")
	// ErrLinkUnrecorded says a post was sent but the ledger does not know it.
	ErrLinkUnrecorded = localized.NewSentinel(clitext.HostFaultLinkUnrecorded, "the link was sent to the operator but its ledger entry could not be written")
	// ErrLinkUnconfirmed says a gateway returned a message together with an error, so the operator may see a post that did not land.
	ErrLinkUnconfirmed = localized.NewSentinel(clitext.HostFaultConnectorSignInUnconfirmed, "a sign in link was posted with an error, so the sign in was cancelled: the link is withdrawn when the gateway allows it, but the operator may still see it")
)

// Needs is where a ledger lives and what it writes with; Aside is where an unreadable file is moved.
type Needs struct {
	Path  string
	Aside string
	Write func(path string, raw []byte, mode os.FileMode) error
	Log   *slog.Logger
}

// Ledger notes the posts sent to the operator; a nil ledger sends without noting anything.
type Ledger struct {
	book     *book
	visible  bool
	reminder Reminder
}

// NewLedger opens the ledger kept at needs.Path.
func NewLedger(needs Needs) *Ledger {
	return &Ledger{book: &book{path: needs.Path, aside: needs.Aside, write: needs.Write, log: needs.Log}}
}

// VisibleOnly is the same ledger noting only the posts of a reminder that stay visible because their withdrawal was refused.
func (l *Ledger) VisibleOnly(reminder Reminder) *Ledger {
	if l == nil {
		return nil
	}
	return &Ledger{book: l.book, visible: true, reminder: reminder}
}

// Verify says why the ledger cannot be used, if it cannot.
func (l *Ledger) Verify() error {
	if l == nil {
		return nil
	}
	_, err := l.book.read()
	return err
}

func (l *Ledger) reserve(pending []Record) ([]Record, error) {
	reserved := make([]Record, 0, len(pending))
	for idx := range pending {
		mark := pending[idx]
		mark.Token = newToken()
		reserved = append(reserved, mark)
	}
	if l == nil || l.visible || len(reserved) == 0 {
		return reserved, nil
	}
	if err := l.book.change(func(records []Record) []Record {
		return append(records, reserved...)
	}); err != nil {
		return nil, err
	}
	return reserved, nil
}

func (l *Ledger) settle(reserved []Record, posts []post) error {
	if l == nil || l.visible {
		return nil
	}
	return l.book.change(func(records []Record) []Record {
		for idx := range reserved {
			records = slices.DeleteFunc(records, func(record Record) bool { return record.Token == reserved[idx].Token })
		}
		for _, sent := range posts {
			records = append(records, sent.record())
		}
		return records
	})
}

func (l *Ledger) keepVisible(posts []post) error {
	if l == nil || !l.visible || len(posts) == 0 {
		return nil
	}
	return l.book.change(func(records []Record) []Record {
		for _, sent := range posts {
			if !slices.ContainsFunc(records, func(record Record) bool { return record.Token == sent.token }) {
				record := sent.record()
				record.Instance = l.reminder.Instance
				record.NoticeID = l.reminder.NoticeID
				records = append(records, record)
			}
		}
		return records
	})
}

func (l *Ledger) forget(posts []post) error {
	if l == nil {
		return nil
	}
	return l.forgetTokens(tokensOf(posts))
}

func (l *Ledger) forgetTokens(tokens []string) error {
	if len(tokens) == 0 {
		return nil
	}
	return l.book.change(func(records []Record) []Record {
		return slices.DeleteFunc(records, func(record Record) bool { return slices.Contains(tokens, record.Token) })
	})
}

func (l *Ledger) disarm(posts []post) error {
	if l == nil || len(posts) == 0 {
		return nil
	}
	tokens := tokensOf(posts)
	return l.book.change(func(records []Record) []Record {
		for idx := range records {
			if slices.Contains(tokens, records[idx].Token) {
				records[idx].Abandon = Wait{}
			}
		}
		return records
	})
}
