package cli_test

import contracts "github.com/Herrscherd/herrscher-contracts"

func mustCmd(cmd contracts.Cmd, err error) contracts.Cmd {
	if err != nil {
		panic(err)
	}
	return cmd
}
