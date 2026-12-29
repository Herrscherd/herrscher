package cli

import (
	"github.com/Herrscherd/herrscher-contracts/command"
)

// TreeName parses text as the name of a command tree node, and records in failures the refusal of an invalid one.
func TreeName(text string, failures *[]error) command.Name {
	name, err := command.ParseName(text)
	if err != nil {
		*failures = append(*failures, err)
	}
	return name
}
