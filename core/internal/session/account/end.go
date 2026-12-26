package account

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/launchcmd"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
)

const (
	carryTimeout   = 2 * time.Minute
	uncarryTimeout = 30 * time.Second
)

// Transfer copies the conversation Token of the account From to the account To, under the name Copy.
type Transfer struct {
	From  string
	To    string
	Token string
	Copy  string
}

// End is the machine whose accounts a session uses. Carry returns the token of the copy, empty when there was nothing to copy. Uncarry removes a copy.
type End interface {
	Check(ctx context.Context, account string) error
	Carry(ctx context.Context, transfer Transfer) (string, error)
	Uncarry(ctx context.Context, account, token string) error
}

// Profiles reads the accounts of this machine.
type Profiles interface {
	Of(vendor string) ([]Profile, error)
	Check(vendor, account string) error
	Conversations(vendor, account string) (conversation.Store, error)
}

// Local is this machine, for a session of Vendor that works in Dir.
type Local struct {
	Vendor   string
	Dir      string
	Profiles Profiles
}

// Check refuses an account this machine does not have.
func (l Local) Check(_ context.Context, account string) error {
	return l.Profiles.Check(l.Vendor, account)
}

// Carry copies the conversation between two accounts of this machine.
func (l Local) Carry(_ context.Context, transfer Transfer) (string, error) {
	source, err := l.Profiles.Conversations(l.Vendor, transfer.From)
	if err != nil {
		return "", err
	}
	target, err := l.Profiles.Conversations(l.Vendor, transfer.To)
	if err != nil {
		return "", err
	}
	carried, err := conversation.CarryCurrent(source, target, l.Dir, transfer.Token, transfer.Copy)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrConversation, err)
	}
	return carried, nil
}

// Uncarry removes a copy from an account of this machine.
func (l Local) Uncarry(_ context.Context, account, token string) error {
	target, err := l.Profiles.Conversations(l.Vendor, account)
	if err != nil {
		return err
	}
	return target.Discard(l.Dir, token)
}

type bounds struct {
	check   time.Duration
	carry   time.Duration
	uncarry time.Duration
}

func defaultBounds() bounds {
	return bounds{check: launch.AccountCheckTimeout, carry: carryTimeout, uncarry: uncarryTimeout}
}

// Remote is another machine, reached through its herrscher.
type Remote struct {
	host   string
	remote sessionmove.RemoteWorktree
	bounds bounds
}

// NewRemote returns the end of host, reached through remote.
func NewRemote(host string, remote sessionmove.RemoteWorktree) Remote {
	return Remote{host: host, remote: remote, bounds: defaultBounds()}
}

// Check refuses an account the host does not have, or that is signed out there.
func (r Remote) Check(ctx context.Context, account string) error {
	if _, err := contracts.ParseProfileName(account); err != nil {
		return ErrBadName
	}
	ctx, cancel := context.WithTimeout(ctx, r.bounds.check)
	defer cancel()
	err := r.remote.CheckProfile(ctx, account)
	if errors.Is(err, sessionmove.ErrProfileUnavailable) {
		return &AbsentError{Vendor: r.remote.Backend, Name: account, Host: r.host}
	}
	return hostFault(err)
}

// Carry copies the conversation between two accounts of the host.
func (r Remote) Carry(ctx context.Context, transfer Transfer) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.bounds.carry)
	defer cancel()
	carried, err := r.remote.CarryProfile(ctx, transfer.From, transfer.To, transfer.Token, transfer.Copy)
	return carried, hostFault(err)
}

// Uncarry removes a copy from an account of the host, even when the command that made it was cancelled.
func (r Remote) Uncarry(ctx context.Context, account, token string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), r.bounds.uncarry)
	defer cancel()
	return hostFault(r.remote.UncarryProfile(ctx, account, token))
}

func requireBackend(session Session) error {
	if session.Host != "" {
		return nil
	}
	binary := launchcmd.Binary(session.Cmd)
	if binary == "" {
		return nil
	}
	if _, err := exec.LookPath(pathFrom(session.Dir, binary)); err != nil {
		return ErrBackendMissing
	}
	return nil
}

func pathFrom(dir, binary string) string {
	if dir == "" || filepath.IsAbs(binary) || !strings.ContainsRune(binary, filepath.Separator) {
		return binary
	}
	return filepath.Join(dir, binary)
}
