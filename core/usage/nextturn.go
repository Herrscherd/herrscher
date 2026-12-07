package usage

import "slices"

// NextTurn is the account a new session of a vendor starts on when it names neither a model nor an account.
type NextTurn struct {
	Vendor  string        `json:"vendor"`
	Account string        `json:"account,omitempty"`
	Outcome ChoiceOutcome `json:"outcome"`
}

// NextTurnOf picks the account a new session of the vendor starts on, the default account first, and nothing without a vendor.
func NextTurnOf(limits []AccountLimits, vendor string) *NextTurn {
	if vendor == "" {
		return nil
	}
	reads := vendorReads(limits, vendor)
	choice := ChooseAccount("", reads)
	name := choice.From
	if choice.Outcome == ChoiceSwitched {
		name = choice.To
	}
	next := &NextTurn{Vendor: vendor, Outcome: choice.Outcome}
	if index := slices.IndexFunc(reads, func(read AccountLimits) bool { return read.Name() == name }); index >= 0 {
		next.Account = reads[index].Account
	}
	return next
}
