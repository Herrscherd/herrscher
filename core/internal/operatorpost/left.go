package operatorpost

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
)

// MaxLeftAttempts is how many starts try to settle a post before the ledger drops it; the post of a reminder is never dropped.
const MaxLeftAttempts = 5

// Restart is what a start settles the posts of the previous run with; Undrawn, when given, runs once for each post the ledger gives up on.
type Restart struct {
	Gateways []gateway.Gateway
	Quiet    quiet.Gate
	Undrawn  func()
	Cut      func(kind string) bool
}

func (r Restart) switchedOff(kind string) bool {
	return r.Cut != nil && r.Cut(kind)
}

type abandonKey struct {
	gateway      string
	conversation string
	wait         string
}

type leftOutcome struct {
	settled   bool
	withdrawn bool
	disarm    bool
	untried   bool
}

// WithdrawLeft withdraws the posts the previous run left, says in their conversation that their wait was abandoned, and returns the records of the reminders still visible.
func (l *Ledger) WithdrawLeft(ctx context.Context, restart Restart) ([]Record, error) {
	if l == nil {
		return nil, nil
	}
	records, err := l.book.read()
	if err != nil {
		l.book.log.Warn("the posts for the operator left by the previous run were not read", "path", l.book.path, "err", err)
		return nil, err
	}
	var settled []string
	remainders := make(map[string]leftOutcome)
	abandoned := make(map[abandonKey]bool)
	for idx := range records {
		record := records[idx]
		if record.Message == "" {
			l.book.log.Warn("a post for the operator left by the previous run has no recorded message: check its conversation by hand", "gateway", record.Gateway, "conversation", record.Conversation)
			settled = append(settled, record.Token)
			continue
		}
		if ctx.Err() != nil || restart.switchedOff(record.Gateway) {
			remainders[record.Token] = leftOutcome{untried: true}
			continue
		}
		outcome := l.settleLeft(ctx, restart, record, abandoned)
		if outcome.settled {
			settled = append(settled, record.Token)
			continue
		}
		remainders[record.Token] = outcome
	}
	if err = l.forgetTokens(settled); err != nil {
		l.book.log.Warn("the posts for the operator left by the previous run were not cleared from the ledger", "path", l.book.path, "err", err)
	}
	dropped, err := l.countRefusals(remainders)
	if err != nil {
		l.book.log.Warn("the refused withdrawals of the posts for the operator were not counted in the ledger", "path", l.book.path, "err", err)
	}
	if restart.Undrawn != nil {
		for range dropped {
			restart.Undrawn()
		}
	}
	return l.remindersAmong(remainders)
}

func (l *Ledger) remindersAmong(remainders map[string]leftOutcome) ([]Record, error) {
	records, err := l.book.read()
	if err != nil {
		return nil, err
	}
	var kept []Record
	for idx := range records {
		record := records[idx]
		if _, refused := remainders[record.Token]; refused && record.NoticeID != "" {
			kept = append(kept, record)
		}
	}
	return kept, nil
}

func (l *Ledger) countRefusals(remainders map[string]leftOutcome) (int, error) {
	if len(remainders) == 0 {
		return 0, nil
	}
	dropped := 0
	err := l.book.change(func(records []Record) []Record {
		kept := make([]Record, 0, len(records))
		for idx := range records {
			record, keep := l.countRefusal(records[idx], remainders)
			if !keep {
				dropped++
				continue
			}
			kept = append(kept, record)
		}
		return kept
	})
	return dropped, err
}

func (l *Ledger) countRefusal(record Record, remainders map[string]leftOutcome) (Record, bool) {
	outcome, refused := remainders[record.Token]
	if !refused || outcome.untried {
		return record, true
	}
	record.Withdrawn = record.Withdrawn || outcome.withdrawn
	if outcome.disarm {
		record.Abandon = Wait{}
	}
	record.Attempts++
	if record.Attempts >= MaxLeftAttempts && record.NoticeID == "" {
		l.book.log.Warn("a post for the operator was dropped from the ledger after its withdrawal or its abandoned notice was refused at every restart: check its conversation by hand", "gateway", record.Gateway, "conversation", record.Conversation, "message", record.Message, "attempts", record.Attempts)
		return record, false
	}
	return record, true
}

func (l *Ledger) settleLeft(ctx context.Context, restart Restart, record Record, abandoned map[abandonKey]bool) leftOutcome {
	withdrawn, withdrawable := record.Withdrawn, true
	if !withdrawn {
		withdrawn, withdrawable = l.withdrawLeftPost(ctx, restart.Gateways, record)
	}
	if record.Abandon.Code == 0 {
		return leftOutcome{settled: withdrawn, withdrawn: withdrawn}
	}
	key := abandonKey{gateway: record.Gateway, conversation: record.Conversation, wait: record.Abandon.ID}
	posted := abandoned[key] || l.sayAbandoned(ctx, restart, record)
	if posted {
		abandoned[key] = true
	}
	if withdrawn || !withdrawable {
		return leftOutcome{settled: posted, withdrawn: withdrawn}
	}
	return leftOutcome{disarm: posted}
}

func (l *Ledger) sayAbandoned(ctx context.Context, restart Restart, record Record) bool {
	notice := contracts.Notice{Code: record.Abandon.Code}
	if restart.Quiet.Holds(notice, false) {
		return true
	}
	for _, chatGateway := range restart.Gateways {
		if !hosts(chatGateway, record) {
			continue
		}
		conv := contracts.Conversation{Gateway: record.Gateway, ID: record.Conversation}
		var err error
		if poster, private := gateway.OperatorPosterOf(chatGateway); private {
			_, err = poster.PostNoticeForOperator(ctx, conv, record.Abandon.Lang, notice)
		} else {
			sink, ok := gateway.Degrade(chatGateway).(gateway.NoticeSink)
			if !ok {
				l.book.log.Warn("the abandoned wait was not posted after the restart: the gateway cannot render a notice", "gateway", record.Gateway, "conversation", record.Conversation)
				return false
			}
			_, err = sink.Notify(ctx, conv, record.Abandon.Lang, notice)
		}
		if err != nil {
			l.book.log.Warn("the abandoned wait was not posted after the restart", "gateway", record.Gateway, "conversation", record.Conversation, "err", err)
		}
		return err == nil
	}
	return false
}

func hosts(chatGateway gateway.Gateway, record Record) bool {
	return chatGateway != nil && chatGateway.Manifest().Kind == record.Gateway
}

func (l *Ledger) withdrawLeftPost(ctx context.Context, gateways []gateway.Gateway, record Record) (bool, bool) {
	withdrawable := false
	for _, chatGateway := range gateways {
		if !hosts(chatGateway, record) {
			continue
		}
		poster, private := gateway.OperatorPosterOf(chatGateway)
		if !private {
			continue
		}
		withdrawable = true
		conv := contracts.Conversation{Gateway: record.Gateway, ID: record.Conversation}
		err := withdrawOnce(ctx, poster, conv, contracts.MessageID(record.Message))
		if err == nil {
			return true, true
		}
		l.book.log.Warn("a post for the operator left by the previous run was not withdrawn", "gateway", record.Gateway, "conversation", record.Conversation, "err", err)
	}
	return false, withdrawable
}

// WithdrawRecord returns how to withdraw the post of a record through the gateways running when it is called.
func (l *Ledger) WithdrawRecord(gateways func() []gateway.Gateway, record Record) func(context.Context) bool {
	return func(ctx context.Context) bool {
		if withdrawn, _ := l.withdrawLeftPost(ctx, gateways(), record); !withdrawn {
			return false
		}
		if err := l.forgetTokens([]string{record.Token}); err != nil {
			l.book.log.Warn("the withdrawn post for the operator was not cleared from the ledger", "path", l.book.path, "err", err)
		}
		return true
	}
}

// WithdrawReminder returns how to withdraw every post noted for a reminder; it says whether none is left.
func (l *Ledger) WithdrawReminder(reminder Reminder, gateways func() []gateway.Gateway) func(context.Context) bool {
	return func(ctx context.Context) bool {
		if l == nil {
			return true
		}
		records, err := l.book.read()
		if err != nil {
			l.book.log.Warn("the posts for the operator could not be read to withdraw a notice", "path", l.book.path, "err", err)
			return false
		}
		withdrawn := true
		for idx := range records {
			record := records[idx]
			if record.Instance == reminder.Instance && record.NoticeID == reminder.NoticeID && !l.WithdrawRecord(gateways, record)(ctx) {
				withdrawn = false
			}
		}
		return withdrawn
	}
}

func withdrawOnce(ctx context.Context, poster gateway.OperatorPoster, conv contracts.Conversation, msg contracts.MessageID) error {
	err := poster.WithdrawForOperator(ctx, conv, msg)
	if err != nil && !errors.Is(err, gateway.ErrMessageAbsent) {
		err = poster.WithdrawForOperator(ctx, conv, msg)
	}
	if errors.Is(err, gateway.ErrMessageAbsent) {
		return nil
	}
	return err
}
