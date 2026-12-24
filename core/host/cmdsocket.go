package host

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/localized"
)

type resultDispatcher interface {
	Dispatch(context.Context, []string) (contracts.Result, error)
	WantsJSON([]string) bool
}

type dispatcher interface {
	Dispatch(context.Context, []string) (string, error)
}

const defaultCommandReadTimeout = 10 * time.Second

type malformedAuditor interface {
	auditMalformed(context.Context) error
}

type cmdRequest = protocol.CommandRequest

type cmdResponse = protocol.CommandResponse

func dispatchLiveCommand(ctx context.Context, messages *clitext.Messages, layout runtimedir.Layout, path string, argv []string) (string, bool, error) {
	if path == "" {
		return "", false, nil
	}
	dialCtx, cancel := context.WithTimeout(ctx, commandDialTimeout)
	defer cancel()
	conn, err := dialCommandSocket(dialCtx, messages, layout, path)
	if err != nil {
		return dialFailure(ctx, messages, err, path)
	}
	defer obs.CloseRead(conn)
	stopClose := closeOnDone(ctx, conn)
	defer stopClose()
	if deadline, ok := ctx.Deadline(); ok {
		obs.LogCleanup(conn.SetDeadline(deadline))
	}
	payload, err := json.Marshal(cmdRequest{Argv: argv, Token: authz.CallerToken(ctx), Lang: clitext.ClientLanguage().String()})
	if err != nil {
		return "", true, err
	}
	if _, writeErr := conn.Write(append(payload, '\n')); writeErr != nil {
		return "", true, cancellationOr(ctx, writeErr)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return "", true, cancellationOr(ctx, err)
	}
	var resp cmdResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		return "", true, messages.CausedFailure(i18n.English, err, clitext.CommandSocketDecode, nil)
	}
	if resp.Protocol != protocol.Version {
		return "", true, errProtocolMismatch
	}
	if resp.Err != nil {
		return "", true, commandFailure(resp)
	}
	if resp.Ok == nil {
		return "", true, errCommandSocketEmpty
	}
	return *resp.Ok, true, nil
}

func dialFailure(ctx context.Context, messages *clitext.Messages, err error, path string) (string, bool, error) {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", true, ctxErr
	}
	if dialAbsent(err, path) {
		return "", false, messages.CausedFailure(i18n.English, errCommandSocketAbsent, clitext.CommandSocketAbsent, map[string]any{clitext.ParamVaultPath: path})
	}
	return "", true, messages.CausedFailure(i18n.English, err, clitext.CommandSocketDial, map[string]any{clitext.ParamVaultPath: path})
}

func commandFailure(resp cmdResponse) error {
	plain := commandSocketError{Message: *resp.Err, output: resp.Output}
	if resp.Notice == "" {
		return &plain
	}
	notice, err := compactwire.DecodeNotice(resp.Notice)
	if err != nil {
		return &plain
	}
	return &noticedSocketError{commandSocketError: plain, notice: notice}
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

func cancellationOr(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}

func openSocket(ctx context.Context, messages *clitext.Messages, layout runtimedir.Layout, path string) (net.Listener, error) {
	if err := ensureSocketFree(ctx, messages, layout, path); err != nil {
		return nil, err
	}
	return listenCommandSocket(ctx, messages, layout, path)
}

var errSocketTaken = localized.NewSentinel(clitext.HostFaultSocketTaken, "another daemon already answers on this socket (same instance, another state file): stop it or pass --instance")

var errInstanceLocked = localized.NewSentinel(clitext.HostFaultInstanceLocked, "another daemon already holds the lock of this instance: stop it or pass --instance")

func refuseTakenInstance(ctx context.Context, messages *clitext.Messages, layout runtimedir.Layout, instID string) error {
	if path := answeringInstanceSocket(ctx, layout, instID); path != "" {
		return messages.CausedFailure(i18n.English, errSocketTaken, clitext.DaemonSocketTaken, map[string]any{clitext.ParamVaultPath: path})
	}
	return nil
}

func answeringInstanceSocket(ctx context.Context, layout runtimedir.Layout, instID string) string {
	for _, path := range instanceSockets(layout, instID) {
		if dialWithin(ctx, path) == nil {
			return path
		}
	}
	return ""
}

func instanceSockets(layout runtimedir.Layout, instID string) []string {
	return []string{CommandSocketPathIn(layout, instID), EventsSocketPathIn(layout, instID)}
}

func dialWithin(ctx context.Context, path string) error {
	dialCtx, cancel := context.WithTimeout(ctx, commandDialTimeout)
	defer cancel()
	conn, err := dialSocketAt(dialCtx, path)
	if err != nil {
		return err
	}
	obs.LogCleanup(conn.Close())
	return nil
}

func ensureSocketFree(ctx context.Context, messages *clitext.Messages, layout runtimedir.Layout, path string) error {
	if socketAnswers(ctx, messages, layout, path) {
		return messages.CausedFailure(i18n.English, errSocketTaken, clitext.DaemonSocketTaken, map[string]any{clitext.ParamVaultPath: path})
	}
	return nil
}

func socketAnswers(ctx context.Context, messages *clitext.Messages, layout runtimedir.Layout, path string) bool {
	conn, err := dialCommandSocket(ctx, messages, layout, path)
	if err != nil {
		return false
	}
	obs.LogCleanup(conn.Close())
	return true
}

type openConns struct {
	mu    sync.Mutex
	conns map[net.Conn]struct{}
}

func newOpenConns() *openConns {
	return &openConns{conns: make(map[net.Conn]struct{})}
}

func (o *openConns) add(conn net.Conn) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.conns[conn] = struct{}{}
}

func (o *openConns) remove(conn net.Conn) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.conns, conn)
}

func (o *openConns) closeAll() {
	o.mu.Lock()
	defer o.mu.Unlock()
	for conn := range o.conns {
		obs.CloseRead(conn)
	}
}

func releaseCommandSockets(acc, commands io.Closer, cancel context.CancelFunc, stopped <-chan struct{}) {
	obs.LogCleanup(acc.Close())
	obs.LogCleanup(commands.Close())
	cancel()
	<-stopped
}

type commandAcceptor struct {
	stopped  <-chan struct{}
	released <-chan struct{}
}

func acceptCommands(ctx context.Context, listener net.Listener, disp dispatcher, readTimeout, joinBudget time.Duration, onOverrun func(budget time.Duration)) commandAcceptor {
	stoppedCh := make(chan struct{})
	releasedCh := make(chan struct{})
	accepting := make(chan struct{})
	var handlers commandHandlers
	conns := newOpenConns()
	go func() {
		defer close(accepting)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conns.add(conn)
			handlers.add()
			go func() {
				defer handlers.done()
				defer conns.remove(conn)
				handleCommandConn(ctx, conn, disp, readTimeout)
			}()
		}
	}()
	go func() {
		<-ctx.Done()
		obs.CloseRead(listener)
		<-accepting
		close(stoppedCh)
		if !handlers.joinWithin(joinBudget) {
			conns.closeAll()
			onOverrun(joinBudget)
		}
		close(releasedCh)
	}()
	return commandAcceptor{stopped: stoppedCh, released: releasedCh}
}

type commandHandlers struct {
	mu     sync.Mutex
	active int
	idle   chan struct{}
}

func (h *commandHandlers) add() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.active == 0 {
		h.idle = make(chan struct{})
	}
	h.active++
}

func (h *commandHandlers) done() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.active--
	if h.active == 0 {
		close(h.idle)
	}
}

func (h *commandHandlers) joinWithin(budget time.Duration) bool {
	h.mu.Lock()
	if h.active == 0 {
		h.mu.Unlock()
		return true
	}
	idle := h.idle
	h.mu.Unlock()
	timer := time.NewTimer(budget)
	defer timer.Stop()
	select {
	case <-idle:
		return true
	case <-timer.C:
		return false
	}
}

func handleCommandConn(ctx context.Context, conn net.Conn, disp dispatcher, readTimeout time.Duration) {
	defer obs.CloseRead(conn)
	obs.LogCleanup(conn.SetReadDeadline(time.Now().Add(readTimeout)))
	reader := bufio.NewReader(conn)
	line, err := reader.ReadBytes('\n')
	resp := cmdResponse{Protocol: protocol.Version}
	var req cmdRequest
	switch {
	case len(line) == 0 && err != nil && !errors.Is(err, os.ErrDeadlineExceeded):
		return
	case json.Unmarshal(line, &req) != nil || len(req.Argv) == 0:
		msg := "command socket: malformed request"
		resp.Err = &msg
		resp.Code = protocol.ErrorMalformedRequest
		obs.LogCleanup(auditMalformedRequest(ctx, disp))
	default:
		callCtx, stopWatching := watchHangUp(ctx, conn, reader, disp)
		out, derr := disp.Dispatch(clitext.WithCallerLanguage(authz.WithCallerToken(callCtx, req.Token), req.Lang), req.Argv)
		stopWatching()
		if derr != nil {
			msg := derr.Error()
			resp.Err = &msg
			resp.Code = protocol.ErrorCommandFailed
			resp.Notice = encodedNotice(derr)
			resp.Output = cli.PartialOutputOf(derr)
		} else {
			resp.Ok = &out
		}
	}
	payload := encodeCommandResponse(resp)
	obs.LogCleanup(conn.SetWriteDeadline(time.Now().Add(readTimeout)))
	obs.LogWriteFailure(conn.Write(append(payload, '\n')))
}

func encodeCommandResponse(resp cmdResponse) []byte {
	payload, err := json.Marshal(resp)
	if err == nil {
		return payload
	}
	obs.LogCleanup(err)
	return encodeCommandFailure()
}

func encodeCommandFailure() []byte {
	msg := "command socket: response could not be encoded"
	payload, err := json.Marshal(cmdResponse{Protocol: protocol.Version, Err: &msg, Code: protocol.ErrorCommandFailed})
	obs.LogCleanup(err)
	return payload
}

func auditMalformedRequest(ctx context.Context, disp dispatcher) error {
	if audit, ok := disp.(malformedAuditor); ok {
		return audit.auditMalformed(ctx)
	}
	return nil
}

type hangUpCancels interface {
	cancelsOnHangUp() bool
}

func watchHangUp(ctx context.Context, conn net.Conn, reader *bufio.Reader, disp dispatcher) (context.Context, func()) {
	aware, ok := disp.(hangUpCancels)
	if !ok || !aware.cancelsOnHangUp() {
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

func closeOnDone(ctx context.Context, conn net.Conn) func() {
	closed := make(chan struct{})
	stopAfter := context.AfterFunc(ctx, func() {
		defer close(closed)
		obs.LogCleanup(conn.Close())
	})
	return func() {
		if !stopAfter() {
			<-closed
		}
	}
}
