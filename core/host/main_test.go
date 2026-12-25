package host

import (
	"fmt"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/internal/testsupport/vaultstate"
)

const connectStandInEnv = "HERRSCHER_TEST_CONNECT_STAND_IN"

func TestMain(m *testing.M) {
	if os.Getenv(connectStandInEnv) != "" {
		if _, err := fmt.Fprint(os.Stdout, strings.Join(os.Args[1:], " ")); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	backendfixture.Declare(&contracts.Default)
	cleanup, err := vaultstate.Isolate()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := gitenvtest.RunMain(m)
	if cleanupErr := cleanup(); cleanupErr != nil {
		fmt.Fprintln(os.Stderr, cleanupErr)
		code = 1
	}
	os.Exit(code)
}
