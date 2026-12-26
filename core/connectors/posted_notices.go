package connectors

import (
	"path/filepath"
	"slices"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const postedNoticesFile = "posted-notices.json"

var (
	errPostedNoticesRead  = localized.NewSentinel(clitext.HostFaultConnectorPostedNoticesRead, "the posted notices waiting for their acknowledgement cannot be read from their ledger")
	errPostedNoticesWrite = localized.NewSentinel(clitext.HostFaultConnectorPostedNoticesWrite, "the posted notices waiting for their acknowledgement cannot be written to their ledger")
)

type postedNotice struct {
	ID       string `json:"id"`
	Withdraw bool   `json:"withdraw,omitempty"`
}

type postedNotices struct {
	mu      sync.Mutex
	file    ledgerFile[map[string][]postedNotice]
	pending map[string][]postedNotice
	unsaved bool
}

func newPostedNotices(dir string) *postedNotices {
	return &postedNotices{file: ledgerFile[map[string][]postedNotice]{
		path:      filepath.Join(dir, postedNoticesFile),
		unread:    errPostedNoticesRead,
		unwritten: errPostedNoticesWrite,
	}}
}

func (p *postedNotices) load() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pending != nil {
		return nil
	}
	pending, err := p.file.load()
	if err != nil {
		return err
	}
	if pending == nil {
		pending = make(map[string][]postedNotice)
	}
	p.pending = pending
	return nil
}

func (p *postedNotices) save() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.unsaved {
		return nil
	}
	if err := p.file.save(p.pending); err != nil {
		return err
	}
	p.unsaved = false
	return nil
}

func (p *postedNotices) add(instance string, notice contracts.OperatorNotice) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pending[instance] = append(p.pending[instance], postedNotice{ID: notice.ID, Withdraw: notice.Withdraw})
	p.unsaved = true
}

func (p *postedNotices) has(instance string, notice contracts.OperatorNotice) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Contains(p.pending[instance], postedNotice{ID: notice.ID, Withdraw: notice.Withdraw})
}

func (p *postedNotices) pendingIDs(instance string) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	ids := make([]string, 0, len(p.pending[instance]))
	for _, notice := range p.pending[instance] {
		ids = append(ids, notice.ID)
	}
	return ids
}

func (p *postedNotices) settle(instance string, ids []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	held := p.pending[instance]
	kept := slices.DeleteFunc(slices.Clone(held), func(notice postedNotice) bool { return slices.Contains(ids, notice.ID) })
	if len(kept) == len(held) {
		return
	}
	p.pending[instance] = kept
	if len(kept) == 0 {
		delete(p.pending, instance)
	}
	p.unsaved = true
}

func (p *postedNotices) forget(instance string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, held := p.pending[instance]; !held {
		return
	}
	delete(p.pending, instance)
	p.unsaved = true
}
