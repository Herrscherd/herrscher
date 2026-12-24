package cli

import contracts "github.com/Herrscherd/herrscher-contracts"

// TreeName parses text as the name of a command tree node, and records in failures the refusal of an invalid one.
func TreeName(text string, failures *[]error) contracts.Name {
	name, err := contracts.ParseName(text)
	if err != nil {
		*failures = append(*failures, err)
	}
	return name
}
