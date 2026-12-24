package usage

import "slices"

// Query says which part of the usage a report covers. An empty account or vendor covers them all.
type Query struct {
	Range   Range
	Account AccountKey
	Vendor  string
}

func (q Query) matches(vendor, account string) bool {
	return (q.Vendor == "" || vendor == q.Vendor) && q.Account.Matches(vendor, account)
}

func (q Query) filter(records []Record) []Record {
	return slices.DeleteFunc(slices.Clone(records), func(record Record) bool {
		return !q.matches(record.Vendor, record.Account)
	})
}
