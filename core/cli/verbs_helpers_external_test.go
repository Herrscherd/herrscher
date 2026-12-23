package cli_test

import contracts "github.com/Herrscherd/herrscher-contracts"

func mustName(text string) contracts.Name {
	name, err := contracts.ParseName(text)
	if err != nil {
		panic(err)
	}
	return name
}
