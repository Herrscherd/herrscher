package cli_test

import contracts "github.com/Herrscherd/herrscher-contracts"

func mustCmd(cmd contracts.Cmd, err error) contracts.Cmd {
	if err != nil {
		panic(err)
	}
	return cmd
}

func mustName(text string) contracts.Name {
	name, err := contracts.ParseName(text)
	if err != nil {
		panic(err)
	}
	return name
}
