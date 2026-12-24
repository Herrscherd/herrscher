package envx

import "strings"

// List splits a comma-separated setting into the set of its non-empty items.
func List(raw string) map[string]bool {
	set := make(map[string]bool)
	for item := range strings.SplitSeq(raw, ",") {
		if item = strings.TrimSpace(item); item != "" {
			set[item] = true
		}
	}
	return set
}

// Over reads env first, then fallback for the names env does not hold.
func Over(env map[string]string, fallback func(string) string) func(string) string {
	return func(name string) string {
		if value, ok := env[name]; ok {
			return value
		}
		return fallback(name)
	}
}
