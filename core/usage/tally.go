package usage

import "slices"

// LocalTally is what the ledger counts for an account without readable limits over the last week.
type LocalTally struct {
	Tokens int64 `json:"tokens"`
	Turns  int   `json:"turns"`
}

// AttachTallies fills the local tally of each account without readable limits from the week records.
func AttachTallies(limits []AccountLimits, week []Record) {
	for index := range limits {
		if !countsLocally(limits[index]) {
			continue
		}
		tally := tallyOf(week, limits[index].Vendor, limits[index].Account)
		limits[index].Tally = &tally
	}
}

func countsLocally(account AccountLimits) bool {
	if account.Status == LimitsFailed {
		return false
	}
	return account.Status != LimitsReady || len(account.Limits) == 0
}

func tallyOf(records []Record, vendor, account string) LocalTally {
	var tally LocalTally
	for index := range records {
		record := &records[index]
		if record.Compaction != nil || record.Vendor != vendor || record.Account != account {
			continue
		}
		tally.Tokens += tokensOf(*record)
		tally.Turns++
	}
	return tally
}

func vendorReads(limits []AccountLimits, vendor string) []AccountLimits {
	var reads []AccountLimits
	for index := range limits {
		if limits[index].Vendor == vendor {
			reads = append(reads, limits[index])
		}
	}
	slices.SortStableFunc(reads, func(left, right AccountLimits) int {
		switch {
		case left.Default == right.Default:
			return 0
		case left.Default:
			return -1
		}
		return 1
	})
	return reads
}
