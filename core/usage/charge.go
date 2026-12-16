package usage

// Charge is the cost and the tokens of one record and whether a subscription paid for it.
type Charge struct {
	Cost         float64
	Tokens       uint64
	Subscription bool
}

// Counted is what a set of charges adds up to once the subscription ones are weighed in.
type Counted struct {
	Cost   float64
	Tokens uint64
}

// ChargesOf lists the charges of the records, compactions left out.
func ChargesOf(records []Record) []Charge {
	charges := make([]Charge, 0, len(records))
	for index := range records {
		record := &records[index]
		if record.Compaction != nil {
			continue
		}
		charges = append(charges, Charge{Cost: record.Cost, Tokens: uint64(max(record.In, 0) + max(record.Out, 0)), Subscription: record.Subscription})
	}
	return charges
}

// CountedSpend sums the charges' cost and tokens, the subscription ones only when asked to count them.
func CountedSpend(charges []Charge, countSubscriptions bool) Counted {
	var counted Counted
	for _, charge := range charges {
		if charge.Subscription && !countSubscriptions {
			continue
		}
		counted.Cost += charge.Cost
		counted.Tokens += charge.Tokens
	}
	return counted
}
