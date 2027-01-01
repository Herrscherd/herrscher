package authz

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
)

// AskingToWrite returns the verb under a rule that makes a human answer for its writes when a plugin contributed it. Any other verb is returned as it is.
func (v Verb) AskingToWrite() Verb {
	if !v.Contributed || !Writes(RequestOf(v)) {
		return v
	}
	if contracts.RoleOperator.Covers(v.Rule.Role) {
		v.Rule.Role = contracts.RoleOperator
	}
	v.Rule.Sessions = asking(v.Rule.Sessions)
	v.Rule.Stewards = asking(v.Rule.Stewards)
	return v
}

func asking(access command.SessionAccess) command.SessionAccess {
	if access == command.SessionNever {
		return access
	}
	return command.SessionAsks
}
