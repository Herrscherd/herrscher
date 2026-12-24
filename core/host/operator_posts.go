package host

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	operatorPostsFileMode = 0o600
	operatorPostsDirMode  = 0o700
)

var errLedgerEntryWithoutToken = localized.NewSentinel(clitext.HostFaultLedgerWithoutToken, "the ledger of the posts for the operator holds an entry without a token: check its conversations, then remove only that entry. Removing the whole file also forgets the sign in links still waiting to be withdrawn")

type abandonedWait struct {
	ID   string         `json:"id"`
	Lang i18n.Language  `json:"lang"`
	Code contracts.Code `json:"code"`
}

type abandonKey struct {
	gateway      string
	conversation string
	wait         string
}

type operatorPostRecord struct {
	Gateway      string        `json:"gateway"`
	Conversation string        `json:"conversation"`
	Message      string        `json:"message"`
	Token        string        `json:"token"`
	Abandon      abandonedWait `json:"abandon,omitzero"`
	Withdrawn    bool          `json:"withdrawn,omitempty"`
	Attempts     int           `json:"attempts,omitempty"`
	Instance     string        `json:"instance,omitempty"`
	NoticeID     string        `json:"notice,omitempty"`
}

type leftOutcome struct {
	settled   bool
	withdrawn bool
	disarm    bool
}

const maxLeftAttempts = 5

func newRecordToken() string {
	return rand.Text()
}

func recordOf(post operatorPost) operatorPostRecord {
	return operatorPostRecord{Gateway: post.conv.Gateway, Conversation: post.conv.ID, Message: string(post.id), Token: post.token, Abandon: post.abandon}
}

type operatorPostLedger struct {
	mu      *sync.Mutex
	path    string
	warned  sync.Once
	write   func(path string, raw []byte, mode os.FileMode) error
	visible bool
	notice  connectors.ReminderKey
	quiet   noticeGate
}

func (l *operatorPostLedger) withQuiet(quiet noticeGate) *operatorPostLedger {
	l.quiet = quiet
	return l
}

func newOperatorPostLedger(dir string) *operatorPostLedger {
	return &operatorPostLedger{mu: &sync.Mutex{}, path: filepath.Join(dir, connectors.OperatorPostsFile), write: atomicfile.Write}
}

func (l *operatorPostLedger) visibleOnly(notice connectors.ReminderKey) *operatorPostLedger {
	if l == nil {
		return nil
	}
	return &operatorPostLedger{mu: l.mu, path: l.path, write: l.write, visible: true, notice: notice}
}

func (l *operatorPostLedger) keepVisible(posts []operatorPost) error {
	if l == nil || !l.visible || len(posts) == 0 {
		return nil
	}
	return l.change(func(records []operatorPostRecord) []operatorPostRecord {
		for _, post := range posts {
			if !slices.ContainsFunc(records, func(record operatorPostRecord) bool { return record.Token == post.token }) {
				record := recordOf(post)
				record.Instance = l.notice.Instance
				record.NoticeID = l.notice.NoticeID
				records = append(records, record)
			}
		}
		return records
	})
}

func (l *operatorPostLedger) reserve(pending []operatorPostRecord) ([]operatorPostRecord, error) {
	reserved := make([]operatorPostRecord, 0, len(pending))
	for idx := range pending {
		mark := pending[idx]
		mark.Token = newRecordToken()
		reserved = append(reserved, mark)
	}
	if l == nil || l.visible || len(reserved) == 0 {
		return reserved, nil
	}
	if err := l.change(func(records []operatorPostRecord) []operatorPostRecord {
		return append(records, reserved...)
	}); err != nil {
		return nil, err
	}
	return reserved, nil
}

func (l *operatorPostLedger) settle(reserved []operatorPostRecord, posts []operatorPost) error {
	if l == nil || l.visible {
		return nil
	}
	return l.change(func(records []operatorPostRecord) []operatorPostRecord {
		for idx := range reserved {
			records = slices.DeleteFunc(records, func(record operatorPostRecord) bool { return record.Token == reserved[idx].Token })
		}
		for _, post := range posts {
			records = append(records, recordOf(post))
		}
		return records
	})
}

func (l *operatorPostLedger) forget(posts []operatorPost) error {
	if l == nil || len(posts) == 0 {
		return nil
	}
	tokens := make([]string, 0, len(posts))
	for _, post := range posts {
		tokens = append(tokens, post.token)
	}
	return l.forgetTokens(tokens)
}

func (l *operatorPostLedger) forgetTokens(tokens []string) error {
	tokens = slices.DeleteFunc(tokens, func(token string) bool { return token == "" })
	if len(tokens) == 0 {
		return nil
	}
	return l.change(func(records []operatorPostRecord) []operatorPostRecord {
		return slices.DeleteFunc(records, func(record operatorPostRecord) bool { return slices.Contains(tokens, record.Token) })
	})
}

func (l *operatorPostLedger) disarm(posts []operatorPost) error {
	if l == nil || len(posts) == 0 {
		return nil
	}
	tokens := make([]string, 0, len(posts))
	for _, post := range posts {
		tokens = append(tokens, post.token)
	}
	return l.change(func(records []operatorPostRecord) []operatorPostRecord {
		for idx := range records {
			if slices.Contains(tokens, records[idx].Token) {
				records[idx].Abandon = abandonedWait{}
			}
		}
		return records
	})
}

func (l *operatorPostLedger) change(edit func([]operatorPostRecord) []operatorPostRecord) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	records, err := l.load()
	if err != nil {
		return err
	}
	return l.save(edit(records))
}

func (l *operatorPostLedger) verify() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err := l.load()
	return err
}

func (l *operatorPostLedger) load() ([]operatorPostRecord, error) {
	raw, err := os.ReadFile(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var records []operatorPostRecord
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, l.setAside(err)
	}
	if slices.ContainsFunc(records, func(record operatorPostRecord) bool { return record.Token == "" }) {
		return nil, errLedgerEntryWithoutToken
	}
	return records, nil
}

func (l *operatorPostLedger) setAside(parseErr error) error {
	aside := l.path + connectors.CorruptSuffix
	if err := os.Rename(l.path, aside); err != nil {
		return errors.Join(parseErr, err)
	}
	if err := os.Chmod(aside, operatorPostsFileMode); err != nil {
		return errors.Join(parseErr, err)
	}
	l.warned.Do(func() {
		slog.Warn("the ledger of the posts for the operator was unreadable: it was set aside and a new one started", "aside", aside, "err", parseErr)
	})
	return nil
}

func (l *operatorPostLedger) save(records []operatorPostRecord) error {
	if len(records) == 0 {
		if err := os.Remove(l.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(l.path), operatorPostsDirMode); err != nil {
		return err
	}
	raw, err := json.Marshal(records)
	if err != nil {
		return err
	}
	return l.write(l.path, raw, operatorPostsFileMode)
}

func (l *operatorPostLedger) withdrawLeft(ctx context.Context, gateways []Deps, undrawn func()) ([]operatorPostRecord, error) {
	if l == nil {
		return nil, nil
	}
	l.mu.Lock()
	records, err := l.load()
	l.mu.Unlock()
	if err != nil {
		slog.Warn("the posts for the operator left by the previous run were not read", "path", l.path, "err", err)
		return nil, err
	}
	var settled []string
	remainders := make(map[string]leftOutcome)
	abandoned := make(map[abandonKey]bool)
	for idx := range records {
		record := records[idx]
		if record.Message == "" {
			slog.Warn("a post for the operator left by the previous run has no recorded message: check its conversation by hand", "gateway", record.Gateway, "conversation", record.Conversation)
			settled = append(settled, record.Token)
			continue
		}
		outcome := leftSettled(ctx, gateways, record, abandoned, l.quiet)
		if outcome.settled {
			settled = append(settled, record.Token)
			continue
		}
		remainders[record.Token] = outcome
	}
	if err = l.forgetTokens(settled); err != nil {
		slog.Warn("the posts for the operator left by the previous run were not cleared from the ledger", "path", l.path, "err", err)
	}
	dropped, err := l.recordRefusals(remainders)
	if err != nil {
		slog.Warn("the refused withdrawals of the posts for the operator were not counted in the ledger", "path", l.path, "err", err)
	}
	for range dropped {
		if undrawn != nil {
			undrawn()
		}
	}
	return l.reminderRemainders(remainders)
}

func (l *operatorPostLedger) reminderRemainders(remainders map[string]leftOutcome) ([]operatorPostRecord, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	records, err := l.load()
	if err != nil {
		return nil, err
	}
	var kept []operatorPostRecord
	for idx := range records {
		record := records[idx]
		if _, refused := remainders[record.Token]; refused && record.NoticeID != "" {
			kept = append(kept, record)
		}
	}
	return kept, nil
}

func (l *operatorPostLedger) withdrawRecord(gateways func() []Deps, record operatorPostRecord) func(context.Context) bool {
	return func(ctx context.Context) bool {
		if withdrawn, _ := withdrawLeftPost(ctx, gateways(), record); !withdrawn {
			return false
		}
		if err := l.forgetTokens([]string{record.Token}); err != nil {
			slog.Warn("the withdrawn post for the operator was not cleared from the ledger", "path", l.path, "err", err)
		}
		return true
	}
}

func (l *operatorPostLedger) withdrawNoticeRecords(notice connectors.ReminderKey, gateways func() []Deps) connectors.Withdrawal {
	return func(ctx context.Context) bool {
		if l == nil {
			return true
		}
		records, err := l.load()
		if err != nil {
			slog.Warn("the posts for the operator could not be read to withdraw a notice", "path", l.path, "err", err)
			return false
		}
		withdrawn := true
		for index := range records {
			if records[index].Instance == notice.Instance && records[index].NoticeID == notice.NoticeID && !l.withdrawRecord(gateways, records[index])(ctx) {
				withdrawn = false
			}
		}
		return withdrawn
	}
}

func (l *operatorPostLedger) recordRefusals(remainders map[string]leftOutcome) ([]operatorPostRecord, error) {
	if len(remainders) == 0 {
		return nil, nil
	}
	var dropped []operatorPostRecord
	err := l.change(func(records []operatorPostRecord) []operatorPostRecord {
		kept := make([]operatorPostRecord, 0, len(records))
		for idx := range records {
			record, keep := recountRefusal(records[idx], remainders)
			if keep {
				kept = append(kept, record)
				continue
			}
			dropped = append(dropped, record)
		}
		return kept
	})
	return dropped, err
}

func recountRefusal(record operatorPostRecord, remainders map[string]leftOutcome) (operatorPostRecord, bool) {
	outcome, refused := remainders[record.Token]
	if !refused {
		return record, true
	}
	record.Withdrawn = record.Withdrawn || outcome.withdrawn
	if outcome.disarm {
		record.Abandon = abandonedWait{}
	}
	record.Attempts++
	if record.Attempts >= maxLeftAttempts && record.NoticeID == "" {
		slog.Warn("a post for the operator was dropped from the ledger after its withdrawal or its abandoned notice was refused at every restart: check its conversation by hand", "gateway", record.Gateway, "conversation", record.Conversation, "message", record.Message, "attempts", record.Attempts)
		return record, false
	}
	return record, true
}

func leftSettled(ctx context.Context, gateways []Deps, record operatorPostRecord, abandoned map[abandonKey]bool, quiet noticeGate) leftOutcome {
	withdrawn, withdrawable := record.Withdrawn, true
	if !withdrawn {
		withdrawn, withdrawable = withdrawLeftPost(ctx, gateways, record)
	}
	if record.Abandon.Code == 0 {
		return leftOutcome{settled: withdrawn, withdrawn: withdrawn}
	}
	key := abandonKey{gateway: record.Gateway, conversation: record.Conversation, wait: record.Abandon.ID}
	posted := abandoned[key] || abandonLeftPost(ctx, gateways, record, quiet)
	if posted {
		abandoned[key] = true
	}
	if withdrawn || !withdrawable {
		return leftOutcome{settled: posted, withdrawn: withdrawn}
	}
	return leftOutcome{disarm: posted}
}

func abandonLeftPost(ctx context.Context, gateways []Deps, record operatorPostRecord, quiet noticeGate) bool {
	notice := contracts.Notice{Code: record.Abandon.Code}
	if quiet.holds(notice, false) {
		return true
	}
	for _, gateway := range gateways {
		if gateway.Gateway == nil || gateway.Gateway.Manifest().Kind != record.Gateway {
			continue
		}
		conv := contracts.Conversation{Gateway: record.Gateway, ID: record.Conversation}
		var err error
		if poster, private := contracts.OperatorPosterOf(gateway.Gateway); private {
			_, err = poster.PostNoticeForOperator(ctx, conv, record.Abandon.Lang, notice)
		} else {
			sink, ok := contracts.Degrade(gateway.Gateway).(contracts.NoticeSink)
			if !ok {
				slog.Warn("the abandoned wait was not posted after the restart: the gateway cannot render a notice", "gateway", record.Gateway, "conversation", record.Conversation)
				return false
			}
			_, err = sink.Notify(ctx, conv, record.Abandon.Lang, notice)
		}
		if err == nil {
			return true
		}
		slog.Warn("the abandoned wait was not posted after the restart", "gateway", record.Gateway, "conversation", record.Conversation, "err", err)
		return false
	}
	return false
}

func withdrawLeftPost(ctx context.Context, gateways []Deps, record operatorPostRecord) (bool, bool) {
	withdrawable := false
	for _, gateway := range gateways {
		if gateway.Gateway == nil || gateway.Gateway.Manifest().Kind != record.Gateway {
			continue
		}
		poster, private := contracts.OperatorPosterOf(gateway.Gateway)
		if !private {
			continue
		}
		withdrawable = true
		conv := contracts.Conversation{Gateway: record.Gateway, ID: record.Conversation}
		err := withdrawOnce(ctx, poster, conv, contracts.MessageID(record.Message))
		if err == nil {
			return true, true
		}
		slog.Warn("a post for the operator left by the previous run was not withdrawn", "gateway", record.Gateway, "conversation", record.Conversation, "err", err)
	}
	return false, withdrawable
}

func withdrawOnce(ctx context.Context, poster contracts.OperatorPoster, conv contracts.Conversation, msg contracts.MessageID) error {
	err := poster.WithdrawForOperator(ctx, conv, msg)
	if err != nil && !errors.Is(err, contracts.ErrMessageAbsent) {
		err = poster.WithdrawForOperator(ctx, conv, msg)
	}
	if errors.Is(err, contracts.ErrMessageAbsent) {
		return nil
	}
	return err
}
