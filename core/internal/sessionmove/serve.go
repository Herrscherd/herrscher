package sessionmove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/localized"
)

// Request is one step asked of the worktree at Dir on this machine. Home is where the backend of the
// kind Backend keeps its transcripts, Token names the conversation, and Want is the manifest an apply rebuilds.
type Request struct {
	Op      Op
	Dir     string
	Home    string
	Backend string
	Token   string
	Copy    string
	Want    Manifest
	Profile string
	Target  string
	Stores  func(profile string) (conversation.Store, error)
	Usable  func(ctx context.Context, profile string) error
}

// ErrManifest refuses a manifest that does not decode.
var ErrManifest = localized.NewSentinel(clitext.HostFaultMoveManifest, "the move manifest is not valid JSON")

// ParseManifest reads the manifest that travels with an apply. Without one, it returns the zero [Manifest].
func ParseManifest(raw string) (Manifest, error) {
	if raw == "" {
		return Manifest{}, nil
	}
	var manifest Manifest
	if err := json.Unmarshal([]byte(raw), &manifest); err != nil {
		return Manifest{}, fmt.Errorf("%w: %w", ErrManifest, err)
	}
	return manifest, nil
}

// Serve runs one step of a remote move on this machine. Its streams are the wire of [RemoteWorktree]: capture
// writes the bundle to stdout and the manifest to stderr, receive reads the bundle from stdin and writes the digest
// as JSON to stdout, transcript and deposit move the transcript through stdout and stdin.
// A step that fails on a known fault also writes a line `herrscher-move-fault: <code>` to stderr, which
// [RemoteWorktree] reads back as that fault whatever the language of this machine.
func Serve(ctx context.Context, req Request, stdin io.Reader, stdout, stderr io.Writer) error {
	err := serve(ctx, req, stdin, stdout, stderr)
	return errors.Join(err, reportFault(stderr, err))
}

func serve(ctx context.Context, req Request, stdin io.Reader, stdout, stderr io.Writer) error {
	local := LocalWorktree{Dir: req.Dir, Home: req.Home, Backend: req.Backend}
	switch req.Op {
	case OpCapture:
		manifest, err := local.Capture(ctx, stdout)
		if err != nil {
			return err
		}
		return writeJSON(stderr, manifest)
	case OpReceive:
		digest, err := local.Receive(ctx, stdin)
		if err != nil {
			return err
		}
		return writeJSON(stdout, struct {
			Digest string `json:"digest"`
		}{Digest: digest})
	case OpApply:
		return local.Apply(ctx, req.Want)
	case OpDiscard:
		return local.Discard(ctx)
	case OpTranscript:
		transcript, err := local.Transcript(ctx, req.Token)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(stdout, transcript)
		return errors.Join(copyErr, transcript.Close())
	case OpDeposit:
		return local.Deposit(ctx, req.Token, stdin)
	case OpAccount:
		return req.Usable(ctx, req.Profile)
	case OpCarry:
		return req.carry(stdout)
	case OpUncarry:
		target, err := req.store(req.Target)
		if err != nil {
			return err
		}
		return target.Discard(req.Dir, req.Token)
	}
	return fmt.Errorf("%w: %q", ErrUnknownOp, req.Op)
}

func (r Request) carry(stdout io.Writer) error {
	from, err := r.store(r.Profile)
	if err != nil {
		return err
	}
	destination, err := r.store(r.Target)
	if err != nil {
		return err
	}
	carried, err := conversation.CarryCurrent(from, destination, r.Dir, r.Token, r.Copy)
	if err != nil {
		return err
	}
	return writeJSON(stdout, struct {
		Token string `json:"token"`
	}{Token: carried})
}

func (r Request) store(profile string) (conversation.Store, error) {
	store, err := r.Stores(profile)
	if err != nil {
		return conversation.Store{}, fmt.Errorf("%w: %w", ErrProfileUnavailable, err)
	}
	return store, nil
}

func writeJSON(dst io.Writer, v any) error {
	encoded, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = dst.Write(append(encoded, '\n'))
	return err
}

const faultPrefix = "herrscher-move-fault: "

type knownFault struct {
	code string
	err  error
}

func knownFaults() []knownFault {
	return []knownFault{
		{code: "not-worktree", err: ErrNotWorktree},
		{code: "digest-mismatch", err: ErrDigestMismatch},
		{code: "bundle-invalid", err: ErrBundleInvalid},
		{code: "head-mismatch", err: ErrHeadMismatch},
		{code: "bundle-too-large", err: ErrBundleTooLarge},
		{code: "transcript-unreadable", err: ErrTranscriptUnreadable},
		{code: "transcript-too-large", err: ErrTranscriptTooLarge},
		{code: "invalid-token", err: conversation.ErrInvalidToken},
		{code: "profile-unavailable", err: ErrProfileUnavailable},
		{code: "conversation-unsupported", err: conversation.ErrUnsupported},
		{code: "token-taken", err: conversation.ErrTokenTaken},
	}
}

func reportFault(stderr io.Writer, err error) error {
	if err == nil {
		return nil
	}
	for _, fault := range knownFaults() {
		if errors.Is(err, fault.err) {
			_, writeErr := io.WriteString(stderr, faultPrefix+fault.code+"\n")
			return writeErr
		}
	}
	return nil
}

func faultIn(stderr string) error {
	for line := range strings.Lines(stderr) {
		code, found := strings.CutPrefix(strings.TrimSpace(line), faultPrefix)
		if !found {
			continue
		}
		for _, fault := range knownFaults() {
			if fault.code == code {
				return fault.err
			}
		}
	}
	return nil
}
