package relocation_test

import (
	"os"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestMain(m *testing.M) {
	backendfixture.Declare(&plugin.Default)
	os.Exit(gitenvtest.RunMain(m))
}
