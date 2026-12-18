package host

import (
	"context"
	"os/exec"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

type installRunner struct {
	digest string
	calls  [][]string
	copies [][2]string
}

func (r *installRunner) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	r.calls = append(r.calls, slices.Clone(argv))
	if argv[0] == "sh" {
		return exec.CommandContext(ctx, "printf", "%s  %s\n", r.digest, argv[len(argv)-1])
	}
	return exec.CommandContext(ctx, "true")
}

func (r *installRunner) Copy(ctx context.Context, src, dst string) *exec.Cmd {
	r.copies = append(r.copies, [2]string{src, dst})
	return exec.CommandContext(ctx, "true")
}

func (r *installRunner) Describe() string { return "install" }

func TestInstallStagedCopiesVerifiesTheIncomingFileThenMovesItIntoPlace(t *testing.T) {
	const digest = "aa11bb22cc33dd44ee55ff66aa11bb22cc33dd44ee55ff66aa11bb22cc33dd44"
	run := &installRunner{digest: digest}
	host := state.Host{Name: "build1"}
	const staged, binDir, bin = "/local/staged/herrscher", "/home/me/.herrscher/bin", "/home/me/.herrscher/bin/herrscher"
	incoming := binDir + "/herrscher.incoming"

	if err := installStaged(t.Context(), run, host, staged, digest, binDir, bin); err != nil {
		t.Fatal(err)
	}
	if want := [][2]string{{staged, incoming}}; !slices.Equal(run.copies, want) {
		t.Fatalf("copies = %v, want the staged binary copied to %s", run.copies, incoming)
	}
	digestCall := findCall(t, run.calls, "sh")
	if got := digestCall[len(digestCall)-1]; got != incoming {
		t.Fatalf("digest computed on %q, want the incoming file %q", got, incoming)
	}
	if last := run.calls[len(run.calls)-1]; !slices.Equal(last, []string{"mv", "-f", incoming, bin}) {
		t.Fatalf("final step = %v, want the incoming file moved over the binary last", last)
	}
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
