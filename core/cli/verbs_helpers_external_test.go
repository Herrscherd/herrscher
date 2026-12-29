package cli_test

import (
	"github.com/Herrscherd/herrscher-contracts/command"
)

func mustName(text string) command.Name {
	name, err := command.ParseName(text)
	if err != nil {
		panic(err)
	}
	return name
}
