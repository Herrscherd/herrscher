package host

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"sync"
	"syscall"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

type resultDispatcher interface {
	Dispatch(context.Context, []string) (contracts.Result, error)
}

type dispatcher interface {
	Dispatch(context.Context, []string) (string, error)
}

const defaultCommandReadTimeout = 10 * time.Second

type malformedAuditor interface {
	auditMalformed(context.Context)
}

type cmdRequest struct {
	Argv  []string `json:"argv"`
	Token string   `json:"token,omitempty"`
	Lang  string   `json:"lang,omitempty"`
}

type cmdResponse struct {
	Ok     *string `json:"ok,omitempty"`
	Err    *string `json:"err,omitempty"`
	Notice string  `json:"notice,omitempty"`
	Output string  `json:"output,omitempty"`
}

func dispatchLiveCommand(ctx context.Context, messages *hostMessages, layout runtimedir.Layout, path string, argv []string) (string, bool, error) {
	if path == "" {
		return "", false, nil
	}
	dialCtx, cancel := context.WithTimeout(ctx, commandDialTimeout)
	defer cancel()
	conn, err := dialCommandSocket(dialCtx, messages, layout, path)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", true, ctxErr
		}
		return "", false, nil
	}
	defer closeRead(conn)
	stopClose := closeOnDone(ctx, conn)
	defer stopClose()
	if deadline, ok := ctx.Deadline(); ok {
		logCleanup(conn.SetDeadline(deadline))
	}
	payload, err := json.Marshal(cmdRequest{Argv: argv, Token: callerTokenFrom(ctx), Lang: clitext.ClientLanguage().String()})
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
		return "", true, wrapHost(messages, err, "command.socket_decode", nil)
	}
	if resp.Err != nil {
		return "", true, commandFailure(resp)
	}
	if resp.Ok == nil {
		return "", true, errCommandSocketEmpty
	}
	return *resp.Ok, true, nil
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
	logCleanup(encodeErr)
	return encoded
}

func cancellationOr(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}

func openSocket(ctx context.Context, messages *hostMessages, layout runtimedir.Layout, path string) (net.Listener, error) {
	if err := ensureSocketFree(ctx, messages, layout, path); err != nil {
		return nil, err
	}
	return listenCommandSocket(ctx, messages, layout, path)
}

var errSocketTaken = errors.New("another daemon already answers on this socket (same instance, another state file): stop it or pass --instance")

var errInstanceLocked = errors.New("another daemon already holds the lock of this instance: stop it or pass --instance")

func refuseTakenInstance(ctx context.Context, messages *hostMessages, layout runtimedir.Layout, instID string) error {
	if path := answeringInstanceSocket(ctx, layout, instID); path != "" {
		return wrapHost(messages, errSocketTaken, "daemon.socket_taken", map[string]any{pathParam: path})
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

func probeInstanceSockets(ctx context.Context, layout runtimedir.Layout, instID string) (string, error) {
	for _, path := range instanceSockets(layout, instID) {
		err := dialWithin(ctx, path)
		if err == nil {
			return path, nil
		}
		if !socketAbsent(err) {
			return path, err
		}
	}
	return "", nil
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
	logCleanup(conn.Close())
	return nil
}

func socketAbsent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED)
}

func ensureSocketFree(ctx context.Context, messages *hostMessages, layout runtimedir.Layout, path string) error {
	if socketAnswers(ctx, messages, layout, path) {
		return wrapHost(messages, errSocketTaken, "daemon.socket_taken", map[string]any{pathParam: path})
	}
	return nil
}

func socketAnswers(ctx context.Context, messages *hostMessages, layout runtimedir.Layout, path string) bool {
	conn, err := dialCommandSocket(ctx, messages, layout, path)
	if err != nil {
		return false
	}
	logCleanup(conn.Close())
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
		closeRead(conn)
	}
}

func releaseCommandSockets(acc, commands io.Closer, cancel context.CancelFunc, stopped <-chan struct{}) {
	logCleanup(acc.Close())
	logCleanup(commands.Close())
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
	var handlers sync.WaitGroup
	conns := newOpenConns()
	go func() {
		defer close(accepting)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conns.add(conn)
			handlers.Add(1)
			go func() {
				defer handlers.Done()
				defer conns.remove(conn)
				handleCommandConn(ctx, conn, disp, readTimeout)
			}()
		}
	}()
	go func() {
		<-ctx.Done()
		closeRead(listener)
		<-accepting
		close(stoppedCh)
		if !joinHandlersWithin(&handlers, joinBudget) {
			conns.closeAll()
			onOverrun(joinBudget)
		}
		close(releasedCh)
	}()
	return commandAcceptor{stopped: stoppedCh, released: releasedCh}
}

func joinHandlersWithin(handlers *sync.WaitGroup, budget time.Duration) bool {
	finished := make(chan struct{})
	go func() {
		handlers.Wait()
		close(finished)
	}()
	timer := time.NewTimer(budget)
	defer timer.Stop()
	select {
	case <-finished:
		return true
	case <-timer.C:
		return false
	}
}

func handleCommandConn(ctx context.Context, conn net.Conn, disp dispatcher, readTimeout time.Duration) {
	defer closeRead(conn)
	logCleanup(conn.SetReadDeadline(time.Now().Add(readTimeout)))
	reader := bufio.NewReader(conn)
	line, err := reader.ReadBytes('\n')
	var resp cmdResponse
	var req cmdRequest
	switch {
	case len(line) == 0 && err != nil:
		return
	case json.Unmarshal(line, &req) != nil || len(req.Argv) == 0:
		msg := "command socket: malformed request"
		resp.Err = &msg
		auditMalformedRequest(ctx, disp)
	default:
		callCtx, stopWatching := watchHangUp(ctx, conn, reader, disp)
		out, derr := disp.Dispatch(clitext.WithCallerLanguage(withCallerToken(callCtx, req.Token), req.Lang), req.Argv)
		stopWatching()
		if derr != nil {
			msg := derr.Error()
			resp.Err = &msg
			resp.Notice = encodedNotice(derr)
			resp.Output = cli.PartialOutputOf(derr)
		} else {
			resp.Ok = &out
		}
	}
	payload, marshalErr := json.Marshal(resp)
	logCleanup(marshalErr)
	logCleanup(conn.SetWriteDeadline(time.Now().Add(readTimeout)))
	logWriteFailure(conn.Write(append(payload, '\n')))
}

func auditMalformedRequest(ctx context.Context, disp dispatcher) {
	if audit, ok := disp.(malformedAuditor); ok {
		audit.auditMalformed(ctx)
	}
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
	logCleanup(conn.SetReadDeadline(time.Time{}))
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
		logCleanup(conn.SetReadDeadline(time.Now()))
		<-watched
		cancel()
	}
}

func closeOnDone(ctx context.Context, conn net.Conn) func() {
	closed := make(chan struct{})
	stopAfter := context.AfterFunc(ctx, func() {
		defer close(closed)
		logCleanup(conn.Close())
	})
	return func() {
		if !stopAfter() {
			<-closed
		}
	}
}
