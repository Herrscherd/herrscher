package agent

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCheckProviderFilesRefusesDataAfterTheFootprintObject(t *testing.T) {
	wt := t.TempDir()
	if err := os.MkdirAll(filepath.Join(wt, ".herrscher"), dirMode); err != nil {
		t.Fatal(err)
	}
	trailing := `{"validated":{},"pending":{}} trailing-junk`
	if err := os.WriteFile(filepath.Join(wt, footprintFile), []byte(trailing), 0o600); err != nil {
		t.Fatal(err)
	}
	format, ok := errors.AsType[*FootprintFormatError](CheckProviderFiles(t.Context(), wt))
	if !ok || format.Path != footprintFile {
		t.Fatalf("CheckProviderFiles over a footprint file with data after its object = %v, want FootprintFormatError for %s", format, footprintFile)
	}
}

func TestAFailedWriteWhoseRetirementFailsReportsBothErrors(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a read-only directory is enforced by unix permissions only, and root writes anywhere")
	}
	wt := t.TempDir()
	if err := os.Mkdir(filepath.Join(wt, claudeMCPFile), dirMode); err != nil {
		t.Fatal(err)
	}
	herrscherDir := filepath.Join(wt, ".herrscher")
	t.Cleanup(func() {
		if err := os.Chmod(herrscherDir, dirMode); err != nil {
			t.Error(err)
		}
	})
	home, err := openHome(wt)
	if err != nil {
		t.Fatal(err)
	}
	writeErr := writeFootprinted(home, claudeMCPFile, []byte("{}\n"), func(string) error {
		return os.Chmod(herrscherDir, 0o500)
	})
	if closeErr := home.close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	joined, ok := writeErr.(interface{ Unwrap() []error })
	if !ok || len(joined.Unwrap()) != 2 {
		t.Fatalf("a failed write whose retirement also failed = %v, want both errors joined", writeErr)
	}
	causes := joined.Unwrap()
	if !strings.Contains(causes[0].Error(), "write .mcp.json") || !strings.Contains(causes[1].Error(), "mcp-footprint.json") {
		t.Fatalf("the joined errors = %q and %q, want the write of %s then the footprint file", causes[0], causes[1], claudeMCPFile)
	}
}
