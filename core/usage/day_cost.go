package usage

// DayCost is the cost that counts toward a daily cap: compaction records count nothing, and subscription records count only when the operator counts subscription usage.
func DayCost(records []Record, countSubscriptions bool) float64 {
	var total float64
	for index := range records {
		record := &records[index]
		if record.Compaction != nil || (record.Subscription && !countSubscriptions) {
			continue
		}
		total += record.Cost
	}
	return total
}
