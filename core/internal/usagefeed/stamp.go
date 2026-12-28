// Package usagefeed gives the usage reports what they read: the accounts of this machine, their limits, and who owns each record.
package usagefeed

import (
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

// Stamp names on each record who owns and pays the session it comes from, as current knows it now.
func Stamp(records []usage.Record, current *state.State, sess state.Session, holdsToken func(connID string) bool) []usage.Record {
	if live, ok := current.FindSession(sess.Name); ok {
		sess = live
	}
	owner := usage.Owner{
		Vendor:       sess.Vendor,
		Account:      sess.Account,
		Host:         sess.Host,
		Person:       sess.Person,
		Connection:   sess.Connection,
		Project:      sess.Project,
		Subscription: current.ConnectionSubscription(sess.Connection),
	}
	owner.NamePayer(holdsToken).Own(records)
	return records
}
