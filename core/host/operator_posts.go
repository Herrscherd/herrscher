package host

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/atomicfile"
)

const (
	operatorPostsFileMode = 0o600
	operatorPostsDirMode  = 0o700
)

type operatorPostRecord struct {
	Gateway      string `json:"gateway"`
	Conversation string `json:"conversation"`
	Message      string `json:"message"`
}

func recordOf(post operatorPost) operatorPostRecord {
	return operatorPostRecord{Gateway: post.conv.Gateway, Conversation: post.conv.ID, Message: string(post.id)}
}

type operatorPostLedger struct {
	mu     sync.Mutex
	path   string
	warned sync.Once
}

func newOperatorPostLedger(dir string) *operatorPostLedger {
	return &operatorPostLedger{path: filepath.Join(dir, connectors.OperatorPostsFile)}
}

func (l *operatorPostLedger) reserve(pending []operatorPostRecord) {
	if l == nil || len(pending) == 0 {
		return
	}
	l.change(func(records []operatorPostRecord) []operatorPostRecord {
		return append(records, pending...)
	})
}

func (l *operatorPostLedger) settle(pending []operatorPostRecord, posts []operatorPost) {
	if l == nil {
		return
	}
	l.change(func(records []operatorPostRecord) []operatorPostRecord {
		for _, mark := range pending {
			if index := slices.Index(records, mark); index >= 0 {
				records = slices.Delete(records, index, index+1)
			}
		}
		for _, post := range posts {
			records = append(records, recordOf(post))
		}
		return records
	})
}

func (l *operatorPostLedger) forget(posts []operatorPost) {
	if l == nil || len(posts) == 0 {
		return
	}
	gone := make([]operatorPostRecord, 0, len(posts))
	for _, post := range posts {
		gone = append(gone, recordOf(post))
	}
	l.forgetRecords(gone)
}

func (l *operatorPostLedger) forgetRecords(gone []operatorPostRecord) {
	l.change(func(records []operatorPostRecord) []operatorPostRecord {
		return slices.DeleteFunc(records, func(record operatorPostRecord) bool { return slices.Contains(gone, record) })
	})
}

func (l *operatorPostLedger) change(edit func([]operatorPostRecord) []operatorPostRecord) {
	l.mu.Lock()
	defer l.mu.Unlock()
	records, err := l.load()
	if err == nil {
		err = l.save(edit(records))
	}
	if err != nil {
		slog.Warn("the ledger of the posts for the operator was not updated", "path", l.path, "err", err)
	}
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
	return atomicfile.Write(l.path, raw, operatorPostsFileMode)
}

func (l *operatorPostLedger) withdrawLeft(ctx context.Context, gateways []Deps) {
	if l == nil {
		return
	}
	l.mu.Lock()
	records, err := l.load()
	l.mu.Unlock()
	if err != nil {
		slog.Warn("the posts for the operator left by the previous run were not read", "path", l.path, "err", err)
		return
	}
	var settled []operatorPostRecord
	for _, record := range records {
		if record.Message == "" {
			slog.Warn("a post for the operator left by the previous run has no recorded message: check its conversation by hand", "gateway", record.Gateway, "conversation", record.Conversation)
			settled = append(settled, record)
			continue
		}
		if withdrawLeftPost(ctx, gateways, record) {
			settled = append(settled, record)
		}
	}
	l.forgetRecords(settled)
}

func withdrawLeftPost(ctx context.Context, gateways []Deps, record operatorPostRecord) bool {
	for _, gateway := range gateways {
		if gateway.Gateway == nil || gateway.Gateway.Manifest().Kind != record.Gateway {
			continue
		}
		poster, private := contracts.OperatorPosterOf(gateway.Gateway)
		if !private {
			continue
		}
		conv := contracts.Conversation{Gateway: record.Gateway, ID: record.Conversation}
		err := poster.WithdrawForOperator(ctx, conv, contracts.MessageID(record.Message))
		if err != nil {
			err = poster.WithdrawForOperator(ctx, conv, contracts.MessageID(record.Message))
		}
		if err == nil {
			return true
		}
		slog.Warn("a post for the operator left by the previous run was not withdrawn", "gateway", record.Gateway, "conversation", record.Conversation, "err", err)
	}
	return false
}
