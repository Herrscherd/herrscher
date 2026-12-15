package service

import (
	"fmt"
	"os"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/internal/testsupport/vaultstate"
)

func TestMain(m *testing.M) {
	cleanup, err := vaultstate.Isolate()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := gitenvtest.RunMain(m)
	if err := cleanup(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 1
	}
	os.Exit(code)
}
