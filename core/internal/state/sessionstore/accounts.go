package sessionstore

import (
	"github.com/Herrscherd/herrscher/core/internal/launchcmd"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Accounts reads and records the account each session of Store works under.
type Accounts struct {
	Store *state.State
}

// Find returns what an account change reads of the session named name.
func (a Accounts) Find(name string) (account.Session, bool) {
	recorded, found := a.Store.FindSession(name)
	if !found {
		return account.Session{}, false
	}
	return account.Session{
		Name:        recorded.Name,
		Vendor:      recorded.Vendor,
		Host:        recorded.Host,
		Account:     recorded.Account,
		ResumeToken: recorded.ResumeToken,
		Cmd:         recorded.Cmd,
		Dir:         launchcmd.Folder(recorded.Dir, recorded.Worktree),
		Project:     recorded.RepoName(),
		RemoteDir:   recorded.RemoteDir(),
	}, true
}

// Record writes the account of a session that still is as it was read. Fresh drops its conversation.
func (a Accounts) Record(read account.Session, profile string, fresh bool) error {
	found, err := a.Store.SetAccount(read.Name, accountRecord(read), profile, fresh)
	return foundOr(read.Name, found, err)
}

// RecordCarried writes the account of a session that still is as it was read, with the token of the conversation carried there.
func (a Accounts) RecordCarried(read account.Session, profile, token string) error {
	found, err := a.Store.SetAccountCarried(read.Name, accountRecord(read), profile, token)
	return foundOr(read.Name, found, err)
}

func accountRecord(read account.Session) state.AccountRecord {
	return state.AccountRecord{Host: read.Host, Account: read.Account, ResumeToken: read.ResumeToken}
}

func foundOr(name string, found bool, err error) error {
	if err != nil || found {
		return err
	}
	return &roster.NotFoundError{Name: name}
}
