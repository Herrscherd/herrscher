package usage

// LocalTally is what the ledger counts for an account without readable limits over the last week.
type LocalTally struct {
	Tokens int64 `json:"tokens"`
	Turns  int   `json:"turns"`
}

// AttachTallies fills the local tally of each account without readable limits from the week records and reports whether any account got one.
func AttachTallies(limits []AccountLimits, week []Record) bool {
	attached := false
	for index := range limits {
		if !countsLocally(limits[index]) {
			continue
		}
		tally := tallyOf(week, limits[index].Vendor, limits[index].Account)
		limits[index].Tally = &tally
		attached = true
	}
	return attached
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
	return reads
}
