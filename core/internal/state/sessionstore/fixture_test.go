package sessionstore_test

import (
	"os"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func TestMain(m *testing.M) {
	backendfixture.Declare(&plugin.Default)
	os.Exit(m.Run())
}
