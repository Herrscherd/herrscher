package sessionforge_test

import (
	"os"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestMain(m *testing.M) {
	os.Exit(gitenvtest.RunMain(m))
}
