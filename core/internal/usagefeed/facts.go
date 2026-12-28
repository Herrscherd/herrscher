package usagefeed

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/usage"
)

// KnownFacts returns what reporter already knows of each account, or nil without a reporter.
func KnownFacts(reporter *usage.Reporter) func() map[accountlist.Key]accountlist.Facts {
	if reporter == nil {
		return nil
	}
	return func() map[accountlist.Key]accountlist.Facts {
		known := reporter.KnownLimits()
		facts := make(map[accountlist.Key]accountlist.Facts, len(known))
		for index := range known {
			facts[accountKeyOf(&known[index])] = factsOf(&known[index])
		}
		return facts
	}
}

func accountKeyOf(entry *usage.AccountLimits) accountlist.Key {
	name := entry.Account
	if name == "" {
		name = contracts.NativeProfile
	}
	return accountlist.Key{Vendor: entry.Vendor, Name: name}
}

func factsOf(entry *usage.AccountLimits) accountlist.Facts {
	count := entry.ProjectCount()
	facts := accountlist.Facts{
		Plan:         entry.Plan,
		Status:       accountlist.LimitsStatus(entry.Status.String()),
		AuthMode:     accountlist.AuthMode(entry.Auth.String()),
		ProjectCount: &count,
		KeyHint:      entry.KeyHint,
		Issuer:       entry.Issuer,
		RenewedAt:    entry.RenewedAt,
	}
	for _, limit := range entry.Limits {
		facts.Limits = append(facts.Limits, accountlist.LimitRow(limit))
	}
	return facts
}
