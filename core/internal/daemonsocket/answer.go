package daemonsocket

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const defaultReadTimeout = 10 * time.Second

// Dispatcher runs one command and returns the text that answers it.
type Dispatcher interface {
	Dispatch(ctx context.Context, argv []string) (string, error)
}

// Server answers the commands of one kind of caller.
type Server struct {
	Commands       Dispatcher
	ReadTimeout    time.Duration
	CancelOnHangUp bool
	OnMalformed    func(ctx context.Context)
	JoinBudget     time.Duration
	OnOverrun      func(budget time.Duration)
}

// Answer reads one command from conn, runs it, writes its response and closes conn.
func (s *Server) Answer(ctx context.Context, conn net.Conn) {
	defer obs.CloseRead(conn)
	timeout := s.readTimeout()
	obs.LogCleanup(conn.SetReadDeadline(time.Now().Add(timeout)))
	reader := bufio.NewReader(conn)
	line, err := reader.ReadBytes('\n')
	if len(line) == 0 && err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
		return
	}
	resp := s.respond(ctx, conn, reader, line)
	resp.Protocol = protocol.Version
	obs.LogCleanup(conn.SetWriteDeadline(time.Now().Add(timeout)))
	obs.LogWriteFailure(conn.Write(append(encode(&resp), '\n')))
}

func (s *Server) readTimeout() time.Duration {
	if s.ReadTimeout == 0 {
		return defaultReadTimeout
	}
	return s.ReadTimeout
}

func (s *Server) respond(ctx context.Context, conn net.Conn, reader *bufio.Reader, line []byte) protocol.CommandResponse {
	var req protocol.CommandRequest
	if json.Unmarshal(line, &req) != nil || len(req.Argv) == 0 {
		if s.OnMalformed != nil {
			s.OnMalformed(ctx)
		}
		return protocol.CommandResponse{Err: new("command socket: malformed request"), Code: protocol.ErrorMalformedRequest}
	}
	callCtx, stopWatching := s.watchHangUp(ctx, conn, reader)
	out, err := s.Commands.Dispatch(clitext.WithCallerLanguage(authz.WithCallerToken(callCtx, req.Token), req.Lang), req.Argv)
	stopWatching()
	if err != nil {
		return protocol.CommandResponse{Err: new(err.Error()), Code: protocol.ErrorCommandFailed, Notice: encodedNotice(err), Output: cli.PartialOutputOf(err)}
	}
	return protocol.CommandResponse{Ok: &out}
}

func (s *Server) watchHangUp(ctx context.Context, conn net.Conn, reader *bufio.Reader) (context.Context, func()) {
	if !s.CancelOnHangUp {
		return ctx, func() {}
	}
	callCtx, cancel := context.WithCancel(ctx)
	obs.LogCleanup(conn.SetReadDeadline(time.Time{}))
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		for {
			if _, err := reader.ReadByte(); err != nil {
				cancel()
				return
			}
		}
	}()
	return callCtx, func() {
		obs.LogCleanup(conn.SetReadDeadline(time.Now()))
		<-watched
		cancel()
	}
}

func encodedNotice(err error) string {
	noticed, ok := errors.AsType[contracts.NoticeError](err)
	if !ok {
		return ""
	}
	encoded, encodeErr := compactwire.EncodeNotice(noticed.Notice())
	obs.LogCleanup(encodeErr)
	return encoded
}

func encode(resp *protocol.CommandResponse) []byte {
	payload, err := json.Marshal(resp)
	if err == nil {
		return payload
	}
	obs.LogCleanup(err)
	payload, err = json.Marshal(protocol.CommandResponse{Protocol: protocol.Version, Err: new("command socket: response could not be encoded"), Code: protocol.ErrorCommandFailed})
	obs.LogCleanup(err)
	return payload
}
