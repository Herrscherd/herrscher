package sessionmove

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
)

func TestFlagArgsRefusesValuesThatCouldBeFlagsOrCarryControlCharacters(t *testing.T) {
	for _, hostile := range []string{"-x", "--target=pro", "a\nb", "a\x00b", "pro\tx"} {
		if _, err := flagArgs("profile", hostile); !errors.Is(err, ErrBadValue) {
			t.Fatalf("flagArgs(%q) err = %v, want ErrBadValue", hostile, err)
		}
	}
	got, err := flagArgs("profile", "pro team", "token", "a;$(id)")
	if err != nil {
		t.Fatalf("plain values: %v", err)
	}
	if want := []string{"--profile=pro team", "--token=a;$(id)"}; !slices.Equal(got, want) {
		t.Fatalf("flagArgs = %q, want %q", got, want)
	}
}

func TestRemoteCarryProfileRefusesAHostileTokenWithoutRunning(t *testing.T) {
	bin, argsOut := fakeHerrscher(t, "")
	_, err := localRemote(bin).CarryProfile(context.Background(), "perso", "pro", "--evil", "copy-1")
	if !errors.Is(err, ErrBadValue) {
		t.Fatalf("CarryProfile err = %v, want ErrBadValue", err)
	}
	if _, statErr := os.Stat(argsOut); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("a refused value must not reach the remote binary, stat err = %v", statErr)
	}
}

func TestRemoteCarryProfileSendsTheProfilesAndReadsTheCopyToken(t *testing.T) {
	bin, argsOut := fakeHerrscher(t, `printf '{"token":"copy-tok"}\n'`)
	remote := localRemote(bin)

	token, err := remote.CarryProfile(context.Background(), "perso", "pro", "tok", "copy-tok")
	if err != nil {
		t.Fatalf("CarryProfile: %v", err)
	}
	if token != "copy-tok" {
		t.Fatalf("token = %q, want the one the remote side wrote", token)
	}
	want := []string{"worktree", "move", "--op", "carry", "--repo", "/repo", "--instance", "inst", "--worktree", hostileDir, "--backend=kind", "--profile=perso", "--target=pro", "--token=tok", "--copy=copy-tok"}
	if got := recordedArgs(t, argsOut); !slices.Equal(got, want) {
		t.Fatalf("argv =\n%q\nwant\n%q", got, want)
	}
}

func TestRemoteCarryProfileRefusesAnAnswerThatIsNotTheRequestedToken(t *testing.T) {
	bin, _ := fakeHerrscher(t, `printf '{"token":"other"}\n'`)
	if _, err := localRemote(bin).CarryProfile(context.Background(), "perso", "pro", "tok", "copy-tok"); err == nil {
		t.Fatal("an answer naming another token must be refused before the caller records it")
	}
}

func TestRemoteCarryProfileAcceptsNoCopyWhenTheConversationHasNoMessage(t *testing.T) {
	bin, _ := fakeHerrscher(t, `printf '{"token":""}\n'`)
	token, err := localRemote(bin).CarryProfile(context.Background(), "perso", "pro", "tok", "copy-tok")
	if err != nil || token != "" {
		t.Fatalf("CarryProfile = %q, %v; want no copy and no error", token, err)
	}
}

func TestRemoteCarryProfileRefusesAnUnreadableAnswer(t *testing.T) {
	bin, _ := fakeHerrscher(t, "echo 'not json'")
	if _, err := localRemote(bin).CarryProfile(context.Background(), "perso", "pro", "tok", "copy-1"); err == nil {
		t.Fatal("an answer that is not the copy's token must be reported")
	}
}

func TestRemoteAccountFaultsComeBackAsTheirSentinel(t *testing.T) {
	bin, _ := fakeHerrscher(t, "echo 'herrscher-move-fault: profile-unavailable' >&2\nexit 1")
	err := localRemote(bin).CheckProfile(context.Background(), "ghost")
	if !errors.Is(err, ErrProfileUnavailable) {
		t.Fatalf("CheckProfile err = %v, want ErrProfileUnavailable", err)
	}
}

func TestServeAccountKeepsAnotherFailureApartFromAnUnavailableProfile(t *testing.T) {
	broken := io.ErrUnexpectedEOF
	req := Request{
		Op:      OpAccount,
		Backend: backendfixture.Kind,
		Profile: "pro",
		Usable:  func(context.Context, string) error { return broken },
	}
	var stderr bytes.Buffer
	err := Serve(context.Background(), req, nil, io.Discard, &stderr)
	if !errors.Is(err, broken) || errors.Is(err, ErrProfileUnavailable) {
		t.Fatalf("Serve err = %v, want only %v", err, broken)
	}
	if fault := faultIn(stderr.String()); fault != nil {
		t.Fatalf("the caller reads %v, want no known fault", fault)
	}
}

func TestServeAccountNamesAnUnknownProfileOnItsStderr(t *testing.T) {
	req := Request{
		Op:      OpAccount,
		Backend: backendfixture.Kind,
		Profile: "ghost",
		Usable: func(context.Context, string) error {
			return fmt.Errorf("%w: %w", ErrProfileUnavailable, accounts.ErrNotFound)
		},
	}
	var stderr bytes.Buffer
	err := Serve(context.Background(), req, nil, io.Discard, &stderr)
	if !errors.Is(err, ErrProfileUnavailable) {
		t.Fatalf("Serve err = %v, want ErrProfileUnavailable", err)
	}
	if !errors.Is(faultIn(stderr.String()), ErrProfileUnavailable) {
		t.Fatalf("stderr %q must carry the fault for the caller", stderr.String())
	}
}

func TestServeAccountAcceptsAUsableProfile(t *testing.T) {
	var asked string
	req := Request{
		Op:      OpAccount,
		Backend: backendfixture.Kind,
		Profile: "pro",
		Usable: func(_ context.Context, profile string) error {
			asked = profile
			return nil
		},
	}
	if err := Serve(context.Background(), req, nil, io.Discard, io.Discard); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	if asked != "pro" {
		t.Fatalf("the profile asked is %q, want pro", asked)
	}
}

func TestServeUncarryDiscardsTheNamedCopy(t *testing.T) {
	store := conversation.Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	path, err := store.TranscriptPath("/src", "copy")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	req := Request{
		Op:     OpUncarry,
		Dir:    "/src",
		Target: "pro",
		Token:  "copy",
		Stores: func(string) (conversation.Store, error) { return store, nil },
	}
	if err := Serve(context.Background(), req, nil, io.Discard, io.Discard); err != nil {
		t.Fatalf("Serve uncarry: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the copy must be gone, stat err = %v", err)
	}
}
