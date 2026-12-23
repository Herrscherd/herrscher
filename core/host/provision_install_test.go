package host

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

const installDigest = "aa11bb22cc33dd44ee55ff66aa11bb22cc33dd44ee55ff66aa11bb22cc33dd44"

type installFake struct {
	digest string
	fail   []string
	calls  [][]string
	copies [][2]string
}

func (r *installFake) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	r.calls = append(r.calls, slices.Clone(argv))
	switch {
	case slices.Contains(r.fail, argv[0]):
		return exec.CommandContext(ctx, "false")
	case argv[0] == "sh":
		return exec.CommandContext(ctx, "printf", "%s  %s\n", r.digest, argv[len(argv)-1])
	}
	return exec.CommandContext(ctx, "true")
}

func (r *installFake) Copy(ctx context.Context, src, dst string) *exec.Cmd {
	r.copies = append(r.copies, [2]string{src, dst})
	if slices.Contains(r.fail, "copy") {
		return exec.CommandContext(ctx, "false")
	}
	return exec.CommandContext(ctx, "true")
}

func (r *installFake) Describe() string { return "install" }

const (
	stagedBinaryPath = "/local/staged/herrscher"
	installBinDir    = "/home/me/.herrscher/bin"
	installBin       = "/home/me/.herrscher/bin/herrscher"
)

func TestInstallStagedCopiesVerifiesTheIncomingFileThenMovesItIntoPlace(t *testing.T) {
	run := &installFake{digest: installDigest}
	host := state.Host{Name: "build1"}

	if err := installStagedBinary(t.Context(), run, host, installDigest, installBinDir, installBin); err != nil {
		t.Fatal(err)
	}
	incoming := onlyCopyDestination(t, run)
	if got := run.copies[0][0]; got != stagedBinaryPath {
		t.Fatalf("copied %q, want the staged binary %s", got, stagedBinaryPath)
	}
	digestCall := findCall(t, run.calls, "sh")
	if got := digestCall[len(digestCall)-1]; got != incoming {
		t.Fatalf("digest computed on %q, want the incoming file %q", got, incoming)
	}
	if last := run.calls[len(run.calls)-1]; !slices.Equal(last, []string{"mv", "-f", incoming, installBin}) {
		t.Fatalf("final step = %v, want the incoming file moved over the binary last", last)
	}
}

func TestInstallStagedNamesEachIncomingFileApart(t *testing.T) {
	run := &installFake{digest: installDigest}
	host := state.Host{Name: "build1"}

	for range 2 {
		if err := installStagedBinary(t.Context(), run, host, installDigest, installBinDir, installBin); err != nil {
			t.Fatal(err)
		}
	}
	first, second := run.copies[0][1], run.copies[1][1]
	if first == second {
		t.Fatalf("two installs wrote the same incoming file %s: they overwrite each other", first)
	}
	for _, incoming := range []string{first, second} {
		if !strings.HasPrefix(incoming, installBinDir+"/"+incomingPrefix+"-") {
			t.Fatalf("incoming file %s must sit in %s under the %s prefix", incoming, installBinDir, incomingPrefix)
		}
	}
}

func TestInstallStagedRemovesItsIncomingFileWhenAStepFails(t *testing.T) {
	for _, failing := range []string{"copy", "sh", "chmod", "mv"} {
		t.Run(failing, func(t *testing.T) {
			run := &installFake{digest: installDigest, fail: []string{failing}}
			if err := installStagedBinary(t.Context(), run, state.Host{Name: "build1"}, installDigest, installBinDir, installBin); err == nil {
				t.Fatalf("a failing %s must fail the install", failing)
			}
			incoming := onlyCopyDestination(t, run)
			if last := run.calls[len(run.calls)-1]; !slices.Equal(last, []string{"rm", "-f", incoming}) {
				t.Fatalf("final step = %v, want the incoming file %s removed", last, incoming)
			}
		})
	}
}

func TestInstallStagedRemovesItsIncomingFileWhenItsContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	run := &installFake{digest: installDigest}
	if err := installStagedBinary(ctx, run, state.Host{Name: "build1"}, installDigest, installBinDir, installBin); err == nil {
		t.Fatal("a cancelled install must fail")
	}
	incoming := onlyCopyDestination(t, run)
	if last := run.calls[len(run.calls)-1]; !slices.Equal(last, []string{"rm", "-f", incoming}) {
		t.Fatalf("final step = %v, want the incoming file %s removed although the context is cancelled", last, incoming)
	}
}

func TestInstallStagedReportsAFailedRemovalWithItsCause(t *testing.T) {
	run := &installFake{digest: installDigest, fail: []string{"copy", "rm"}}
	err := installStagedBinary(t.Context(), run, state.Host{Name: "build1"}, installDigest, installBinDir, installBin)
	if _, ok := errors.AsType[*copyError](err); !ok {
		t.Fatalf("a failed removal must keep the copy failure as its cause, got %v", err)
	}
	if !strings.Contains(err.Error(), "rm") {
		t.Fatalf("a failed removal must be reported with the failing command, got %q", err.Error())
	}
}

func TestInstallStagedKeepsGoingWhenTheSweepFails(t *testing.T) {
	run := &installFake{digest: installDigest, fail: []string{"find"}}
	if err := installStagedBinary(t.Context(), run, state.Host{Name: "build1"}, installDigest, installBinDir, installBin); err != nil {
		t.Fatalf("a failed sweep of stale incoming files must not stop the install, got %v", err)
	}
	sweep := findCall(t, run.calls, "find")
	want := []string{"find", installBinDir, "-maxdepth", "1", "-name", incomingPrefix + "*", "-mmin", "+60", "-delete"}
	if !slices.Equal(sweep, want) {
		t.Fatalf("sweep = %v, want %v", sweep, want)
	}
	if last := run.calls[len(run.calls)-1]; last[0] != "mv" {
		t.Fatalf("final step = %v, want the install to finish with the move", last)
	}
}

func installStagedBinary(ctx context.Context, run *installFake, host state.Host, digest, binDir, bin string) error {
	return installStaged(ctx, run, host, stagedBinaryPath, digest, binDir, bin)
}

func onlyCopyDestination(t *testing.T, run *installFake) string {
	t.Helper()
	if len(run.copies) != 1 {
		t.Fatalf("copies = %v, want exactly one copy", run.copies)
	}
	return run.copies[0][1]
}

func findCall(t *testing.T, calls [][]string, first string) []string {
	t.Helper()
	for _, call := range calls {
		if call[0] == first {
			return call
		}
	}
	t.Fatalf("no %s call among %v", first, calls)
	return nil
}
