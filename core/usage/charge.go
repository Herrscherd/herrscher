package usage

type Charge struct {
	Cost         float64
	Subscription bool
}

func ChargesOf(records []Record) []Charge {
	charges := make([]Charge, 0, len(records))
	for index := range records {
		record := &records[index]
		if record.Compaction != nil {
			continue
		}
		charges = append(charges, Charge{Cost: record.Cost, Subscription: record.Subscription})
	}
	return charges
}

func CountedCost(charges []Charge, countSubscriptions bool) float64 {
	var total float64
	for _, charge := range charges {
		if charge.Subscription && !countSubscriptions {
			continue
		}
		total += charge.Cost
	}
	return total
}
