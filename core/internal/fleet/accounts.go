package fleet

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/termpaint"
	"github.com/Herrscherd/herrscher/internal/boundedbuf"
)

const (
	// AccountsLimit bounds the reading of the accounts of every host, which are read side by side.
	AccountsLimit = roundLimit + 10*time.Second

	accountsAnswerLimit = 64 << 10
	accountsReasonLimit = 1 << 10
	accountsWaitDelay   = time.Second
)

var errAccountsTruncated = errors.New("the answer is too long")

type hostReplyError struct {
	reason string
	failed error
}

func (e *hostReplyError) Error() string { return termpaint.Escape(e.reason).String() }

func (e *hostReplyError) Unwrap() error { return e.failed }

// HostAccounts is the vendor accounts connected on Host, or the Fault that kept them from being read.
type HostAccounts struct {
	Host     string
	Accounts accountlist.List
	Fault    *Finding
}

// Accounts asks every registered host for its accounts, side by side.
func (d *Desk) Accounts(ctx context.Context) []HostAccounts {
	hosts := d.Hosts()
	read := make([]HostAccounts, len(hosts))
	tasks := make([]func(), len(hosts))
	for index := range hosts {
		tasks[index] = func() { read[index] = d.accountsOf(ctx, &hosts[index]) }
	}
	together(tasks...)
	return read
}

// AccountsOf asks the host called name for its accounts.
func (d *Desk) AccountsOf(ctx context.Context, name string) (HostAccounts, error) {
	host, err := d.find(name)
	if err != nil {
		return HostAccounts{}, err
	}
	return d.accountsOf(ctx, &host), nil
}

func (d *Desk) accountsOf(ctx context.Context, host *Host) HostAccounts {
	read := HostAccounts{Host: host.Name}
	if host.Bin == "" {
		read.Fault = &Finding{Key: clitext.HostCheckNoProvision, Params: clitext.Params{clitext.ParamHost: host.Name}}
		return read
	}
	run, err := d.connect.Open(*host)
	if err != nil {
		read.Fault = &Finding{Cause: err}
		return read
	}
	within(ctx, d.rounds.Probe, func(ctx context.Context) { read.Accounts, read.Fault = listAccounts(ctx, run, host.Bin) })
	return read
}

func listAccounts(ctx context.Context, run Runner, bin string) (accountlist.List, *Finding) {
	command := run.Command(ctx, "", bin, "account", "list", "--json")
	stdout, stderr := boundedbuf.New(accountsAnswerLimit), boundedbuf.New(accountsReasonLimit)
	command.Stdout, command.Stderr = stdout, stderr
	command.WaitDelay = accountsWaitDelay
	if err := command.Run(); err != nil {
		return nil, accountsFault(ctx, err, stderr.String())
	}
	if stdout.Truncated() {
		return nil, &Finding{Key: clitext.HostAccountsUnreadable, Cause: errAccountsTruncated}
	}
	listed, err := accountlist.Parse([]byte(stdout.String()))
	if err != nil {
		return nil, &Finding{Key: clitext.HostAccountsUnreadable, Cause: err}
	}
	return listed, nil
}

func accountsFault(ctx context.Context, err error, said string) *Finding {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return &Finding{Key: clitext.HostFaultUnreachable, Cause: ErrTimedOut}
	}
	cause := err
	if said = strings.TrimSpace(said); said != "" {
		cause = &hostReplyError{reason: said, failed: err}
	}
	if runner.IsTransportFailure(err) {
		return &Finding{Key: clitext.HostFaultUnreachable, Cause: cause}
	}
	return &Finding{Key: clitext.HostAccountsUnreadable, Cause: cause}
}
