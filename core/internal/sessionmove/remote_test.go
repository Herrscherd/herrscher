package sessionmove

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/shellquote"
)

const hostileDir = "/work trees/a;b $(touch pwned) `id`"

func fakeHerrscher(t *testing.T, body string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	argsOut := filepath.Join(dir, "args")
	bin := filepath.Join(dir, "herrscher")
	script := "#!/bin/sh\nprintf '%s\\0' \"$@\" > '" + argsOut + "'\n" + body + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, argsOut
}

func recordedArgs(t *testing.T, argsOut string) []string {
	t.Helper()
	raw, err := os.ReadFile(argsOut)
	if err != nil {
		t.Fatalf("the fake herrscher recorded nothing: %v", err)
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
}

func localRemote(bin string) RemoteWorktree {
	return RemoteWorktree{Run: runner.Local{}, Bin: bin, Repo: "/repo", Instance: "inst", Dir: hostileDir, Backend: "kind"}
}

func TestRemoteCommandPassesHostileArgumentsWhole(t *testing.T) {
	bin, argsOut := fakeHerrscher(t, "")
	remote := localRemote(bin)
	manifest := Manifest{Head: "h", Snapshot: "s", Index: "i", Digest: "d", Branch: "b c;$(id)"}
	if err := remote.Apply(context.Background(), manifest); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	got := recordedArgs(t, argsOut)
	want := []string{"worktree", "move", "--op", "apply", "--repo", "/repo", "--instance", "inst", "--worktree", hostileDir, "--manifest", `{"branch":"b c;$(id)","head":"h","snapshot":"s","index":"i","digest":"d"}`}
	if !slices.Equal(got, want) {
		t.Fatalf("argv =\n%q\nwant\n%q", got, want)
	}
}

func TestRemoteCommandQuotesEveryArgumentOverSSH(t *testing.T) {
	remote := RemoteWorktree{
		Run:      runner.SSH{Target: "box.example"},
		Bin:      "herrscher",
		Repo:     "/r;$(touch x)",
		Instance: "i'n",
		Dir:      hostileDir,
	}
	cmd := remote.command(context.Background(), OpDeposit, "--token", "t; rm -rf ~")
	argv := []string{"herrscher", "worktree", "move", "--op", "deposit", "--repo", "/r;$(touch x)", "--instance", "i'n", "--worktree", hostileDir, "--token", "t; rm -rf ~"}
	last := cmd.Args[len(cmd.Args)-1]
	if want := "exec " + shellquote.Join(argv); last != want {
		t.Fatalf("remote script =\n%s\nwant\n%s", last, want)
	}
	if target := cmd.Args[len(cmd.Args)-2]; target != "box.example" {
		t.Fatalf("ssh target = %q, want the host right before the script", target)
	}
}

func TestRemoteCaptureStreamsTheBundleAndReadsTheManifest(t *testing.T) {
	bin, _ := fakeHerrscher(t, `printf 'bundle-bytes'
printf '%s\n' '{"branch":"main","head":"h","snapshot":"s","index":"i","digest":"d"}' >&2`)
	var out bytes.Buffer
	manifest, err := localRemote(bin).Capture(context.Background(), &out)
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}
	if out.String() != "bundle-bytes" {
		t.Fatalf("bundle = %q", out.String())
	}
	if manifest.Head != "h" || manifest.Digest != "d" || manifest.Branch != "main" {
		t.Fatalf("manifest = %+v", manifest)
	}
}

func TestRemoteCaptureKeepsRawStderrOutOfItsError(t *testing.T) {
	bin, _ := fakeHerrscher(t, "echo 'not a worktree' >&2\nexit 3")
	_, err := localRemote(bin).Capture(context.Background(), io.Discard)
	if err == nil || !strings.HasPrefix(err.Error(), "remote capture: ") {
		t.Fatalf("err = %v, want the operation named", err)
	}
	if strings.Contains(err.Error(), "not a worktree") {
		t.Fatalf("err = %v, the raw remote stderr must stay out of the error", err)
	}
}

func TestRemoteCaptureKeepsAKnownFaultMessage(t *testing.T) {
	bin, _ := fakeHerrscher(t, "echo 'herrscher-move-fault: not-worktree' >&2\nexit 3")
	_, err := localRemote(bin).Capture(context.Background(), io.Discard)
	if !errors.Is(err, ErrNotWorktree) {
		t.Fatalf("err = %v, want ErrNotWorktree", err)
	}
}

func TestRemoteReceiveSendsTheBundleAndReadsItsDigest(t *testing.T) {
	bin, _ := fakeHerrscher(t, `printf '{"digest":"%s"}\n' "$(sha256sum | cut -d' ' -f1)"`)
	input := []byte("streamed bundle")
	digest, err := localRemote(bin).Receive(context.Background(), bytes.NewReader(input))
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if digest != sha256Hex(input) {
		t.Fatalf("digest = %s, want the digest of what was streamed", digest)
	}
}

func TestRemoteTranscriptStreamsAndReportsItsExit(t *testing.T) {
	bin, _ := fakeHerrscher(t, "printf 'conversation'")
	reader, err := localRemote(bin).Transcript(context.Background(), "tok")
	if err != nil {
		t.Fatalf("Transcript: %v", err)
	}
	got, readErr := io.ReadAll(reader)
	if readErr != nil {
		t.Fatalf("read the transcript: %v", readErr)
	}
	if err := reader.Close(); err != nil || string(got) != "conversation" {
		t.Fatalf("transcript = %q, close = %v", got, err)
	}
}

func TestRemoteTranscriptCloseReportsAFailedStream(t *testing.T) {
	bin, _ := fakeHerrscher(t, "echo 'no transcript' >&2\nexit 2")
	reader, err := localRemote(bin).Transcript(context.Background(), "tok")
	if err != nil {
		t.Fatalf("Transcript: %v", err)
	}
	if _, readErr := io.ReadAll(reader); readErr != nil {
		t.Fatalf("read the transcript: %v", readErr)
	}
	err = reader.Close()
	if err == nil || !strings.HasPrefix(err.Error(), "remote transcript: ") {
		t.Fatalf("Close = %v, want the failed step named", err)
	}
	if strings.Contains(err.Error(), "no transcript") {
		t.Fatalf("Close = %v, the raw remote stderr must stay out of the error", err)
	}
}

func TestRemoteDiscardAndDepositRunTheirSteps(t *testing.T) {
	bin, argsOut := fakeHerrscher(t, "cat >/dev/null")
	remote := localRemote(bin)
	if err := remote.Discard(context.Background()); err != nil {
		t.Fatalf("Discard: %v", err)
	}
	if got := recordedArgs(t, argsOut); !slices.Contains(got, "discard") {
		t.Fatalf("discard not sent: %q", got)
	}
	if err := remote.Deposit(context.Background(), "tok", strings.NewReader("conversation")); err != nil {
		t.Fatalf("Deposit: %v", err)
	}
	if got := recordedArgs(t, argsOut); !slices.Contains(got, "deposit") || !slices.Contains(got, "kind") || !slices.Contains(got, "tok") {
		t.Fatalf("deposit not sent with its backend and its token: %q", got)
	}
}

func TestRemoteWorktreeWithoutCreatorOrRemoverRefuses(t *testing.T) {
	remote := localRemote("herrscher")
	if err := remote.Prepare(context.Background()); !errors.Is(err, ErrNoCreator) {
		t.Fatalf("Prepare = %v, want ErrNoCreator", err)
	}
	if err := remote.Retire(context.Background()); !errors.Is(err, ErrNoRemover) {
		t.Fatalf("Retire = %v, want ErrNoRemover", err)
	}
}

func TestRemoteRunsItsCreateAndRemoveFunctions(t *testing.T) {
	created, removed := false, false
	remote := localRemote("herrscher")
	remote.Create = func(context.Context) error { created = true; return nil }
	remote.Remove = func(context.Context) error { removed = true; return nil }
	if err := remote.Prepare(context.Background()); err != nil || !created {
		t.Fatalf("Prepare = %v, created = %v", err, created)
	}
	if err := remote.Retire(context.Background()); err != nil || !removed {
		t.Fatalf("Retire = %v, removed = %v", err, removed)
	}
}

func TestServeNamesAMissingTranscriptOnItsStderr(t *testing.T) {
	var stdout, stderr bytes.Buffer
	req := Request{Op: OpTranscript, Dir: filepath.Join(t.TempDir(), "worktree"), Home: t.TempDir(), Backend: backendfixture.Kind, Token: "tok"}
	err := Serve(context.Background(), req, strings.NewReader(""), &stdout, &stderr)
	if !errors.Is(err, ErrTranscriptUnreadable) {
		t.Fatalf("Serve = %v, want ErrTranscriptUnreadable", err)
	}
	if fault := faultIn(stderr.String()); !errors.Is(fault, ErrTranscriptUnreadable) {
		t.Fatalf("stderr = %q, want the transcript fault line", stderr.String())
	}
}

func TestRemoteTranscriptCarriesTheFaultTheRemoteSideNamed(t *testing.T) {
	bin, _ := fakeHerrscher(t, "echo 'herrscher-move-fault: transcript-unreadable' >&2\necho 'herrscher: anything' >&2\nexit 1")
	reader, err := localRemote(bin).Transcript(context.Background(), "tok")
	if err != nil {
		t.Fatalf("Transcript: %v", err)
	}
	if _, readErr := io.ReadAll(reader); readErr != nil {
		t.Fatalf("read the transcript: %v", readErr)
	}
	closeErr := reader.Close()
	if !errors.Is(closeErr, ErrTranscriptUnreadable) || closeErr.Error() != ErrTranscriptUnreadable.Error() {
		t.Fatalf("Close = %v, want exactly ErrTranscriptUnreadable", closeErr)
	}
}
