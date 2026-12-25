package daemonlink

import (
	"bufio"
	"context"
	"encoding/json"
	"net"

	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/openconn"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

// Dispatch runs argv inside the daemon that listens at path and returns its output. It fails with a NotRunningError when
// none does: a client that meant to speak to the daemon must hear that it could not, rather than act on a second copy of
// the state.
func Dispatch(ctx context.Context, layout runtimedir.Layout, path string, argv []string) (string, error) {
	conn, err := Dial(ctx, layout, path)
	if err != nil {
		return "", err
	}
	defer obs.CloseRead(conn)
	stopClose := openconn.CloseOnDone(ctx, conn)
	defer stopClose()
	if deadline, ok := ctx.Deadline(); ok {
		obs.LogCleanup(conn.SetDeadline(deadline))
	}
	line, err := exchange(conn, protocol.CommandRequest{Argv: argv, Token: authz.CallerToken(ctx), Lang: clitext.ClientLanguage().String()})
	if err != nil {
		return "", cancellationOr(ctx, err)
	}
	return answerOf(line)
}

// Forward is Dispatch for a caller that can also run argv itself. It reports false when no daemon listens, and the caller is
// then free to answer as it did before there was a daemon to ask. Any other failure is reported as handled, with its error.
func Forward(ctx context.Context, layout runtimedir.Layout, path string, argv []string) (string, bool, error) {
	out, err := Dispatch(ctx, layout, path, argv)
	if IsNotRunning(err) {
		return "", false, nil
	}
	return out, true, err
}

func exchange(conn net.Conn, req protocol.CommandRequest) ([]byte, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	if _, writeErr := conn.Write(append(payload, '\n')); writeErr != nil {
		return nil, writeErr
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return nil, err
	}
	return line, nil
}

func answerOf(line []byte) (string, error) {
	var resp protocol.CommandResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		return "", &decodeError{cause: err}
	}
	switch {
	case resp.Protocol != protocol.Version:
		return "", errProtocolMismatch
	case resp.Err != nil:
		return "", commandFailure(&resp)
	case resp.Ok == nil:
		return "", errEmptyAnswer
	}
	return *resp.Ok, nil
}

func commandFailure(resp *protocol.CommandResponse) error {
	plain := commandError{message: *resp.Err, output: resp.Output}
	if resp.Notice == "" {
		return &plain
	}
	notice, err := compactwire.DecodeNotice(resp.Notice)
	if err != nil {
		return &plain
	}
	return &noticedError{commandError: plain, notice: notice}
}

func cancellationOr(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}
