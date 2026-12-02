package sessionmove

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
)

// Request is one step asked of the worktree at Dir on this machine. Home is where the backend keeps its
// transcripts, Token names the conversation, and Want is the manifest an apply rebuilds.
type Request struct {
	Op    Op
	Dir   string
	Home  string
	Token string
	Want  Manifest
}

// Serve runs one step of a remote move on this machine. Its streams are the wire of [RemoteWorktree]: capture
// writes the bundle to stdout and the manifest to stderr, receive reads the bundle from stdin and writes the digest
// as JSON to stdout, transcript and deposit move the transcript through stdout and stdin.
func Serve(ctx context.Context, req Request, stdin io.Reader, stdout, stderr io.Writer) error {
	local := LocalWorktree{Dir: req.Dir, Home: req.Home}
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
		defer func() { _ = transcript.Close() }()
		_, err = io.Copy(stdout, transcript)
		return err
	case OpDeposit:
		return local.Deposit(ctx, req.Token, stdin)
	}
	return fmt.Errorf("%w: %q", ErrUnknownOp, req.Op)
}

func writeJSON(w io.Writer, v any) error {
	encoded, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = w.Write(append(encoded, '\n'))
	return err
}
