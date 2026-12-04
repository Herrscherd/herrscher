package agent

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckProviderFilesRefusesAFootprintFileOfAnEarlierFormat(t *testing.T) {
	wt := t.TempDir()
	if err := os.MkdirAll(filepath.Join(wt, ".herrscher"), dirMode); err != nil {
		t.Fatal(err)
	}
	earlier := `{"` + claudeMCPFile + `":"0123456789abcdef"}`
	if err := os.WriteFile(filepath.Join(wt, footprintFile), []byte(earlier), 0o600); err != nil {
		t.Fatal(err)
	}
	format, ok := errors.AsType[*FootprintFormatError](CheckProviderFiles(t.Context(), wt))
	if !ok || format.Path != footprintFile {
		t.Fatalf("CheckProviderFiles over a footprint file of the earlier format = %v, want FootprintFormatError for %s", format, footprintFile)
	}
}

func TestAFailedWriteRetiresItsPendingFootprint(t *testing.T) {
	wt := t.TempDir()
	if err := os.Mkdir(filepath.Join(wt, claudeMCPFile), dirMode); err != nil {
		t.Fatal(err)
	}
	err := withHome(wt, func(home homeFS) error {
		if writeErr := writeFootprinted(home, claudeMCPFile, []byte("{}\n"), nil); writeErr == nil {
			return errors.New("the write over a directory succeeded")
		}
		recorded, readErr := readFootprints(home)
		if readErr != nil {
			return readErr
		}
		if _, pending := recorded.Pending[claudeMCPFile]; pending {
			return errors.New("the pending footprint of the failed write stayed in the footprint file")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
