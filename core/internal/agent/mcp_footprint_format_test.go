package agent

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAFailedWriteRetiresItsPendingFootprint(t *testing.T) {
	wt := t.TempDir()
	if err := os.Mkdir(filepath.Join(wt, fixtureFile), dirMode); err != nil {
		t.Fatal(err)
	}
	err := withHome(wt, func(home homeFS) error {
		if writeErr := writeFootprinted(home, fixtureFile, []byte("{}\n"), nil); writeErr == nil {
			return errors.New("the write over a directory succeeded")
		}
		recorded, readErr := readFootprints(home)
		if readErr != nil {
			return readErr
		}
		if _, pending := recorded.Pending[fixtureFile]; pending {
			return errors.New("the pending footprint of the failed write stayed in the footprint file")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
