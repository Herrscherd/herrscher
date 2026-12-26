package sessionstore_test

import (
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func TestMain(m *testing.M) {
	backendfixture.Declare(&contracts.Default)
	os.Exit(m.Run())
}
