//go:build linux || darwin

package skilllibrary

import (
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"
)

type projectResult struct {
	report ProjectionReport
	err    error
}

func projectBounded(t *testing.T, lib *Library, base string, standings []Standing) (ProjectionReport, error) {
	t.Helper()
	done := make(chan projectResult, 1)
	go func() {
		report, err := projectRaw(lib, base, standings)
		done <- projectResult{report: report, err: err}
	}()
	select {
	case result := <-done:
		return result.report, result.err
	case <-time.After(30 * time.Second):
		t.Fatal("the projection blocked on a pipe inside a copy")
	}
	return ProjectionReport{}, nil
}

func TestProjectionTreatsAPipeInACopyAsModifiedWithoutOpeningIt(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	pipe := filepath.Join(copyDirOf(base), "scripts", "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := projectBounded(t, lib, base, activeWeb(t, lib))
	if err != nil {
		t.Fatalf("err = %v, want none", err)
	}
	if !slices.Contains(report.Diverged, copyKeyOf()) {
		t.Fatalf("diverged = %v, want the copy with a pipe kept", report.Diverged)
	}
	if _, statErr := os.Lstat(pipe); statErr != nil {
		t.Fatalf("pipe removed: %v", statErr)
	}
	report, err = projectBounded(t, lib, base, inactiveWeb(t, lib))
	if err != nil {
		t.Fatalf("err = %v, want none", err)
	}
	if !slices.Equal(report.SetAside, []string{".kept/alpha/web-1"}) {
		t.Fatalf("set aside = %v, want the copy with a pipe set aside", report.SetAside)
	}
	if _, statErr := os.Lstat(filepath.Join(base, ".kept", "alpha", "web-1", "scripts", "pipe")); statErr != nil {
		t.Fatalf("pipe not set aside with its copy: %v", statErr)
	}
}
