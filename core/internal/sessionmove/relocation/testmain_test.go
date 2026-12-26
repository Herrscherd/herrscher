package relocation_test

import (
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestMain(m *testing.M) {
	backendfixture.Declare(&contracts.Default)
	os.Exit(gitenvtest.RunMain(m))
}
