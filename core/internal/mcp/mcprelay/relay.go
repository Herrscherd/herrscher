// Package mcprelay carries one provider's MCP stdio traffic to a Streamable HTTP server with a fresh OAuth header.
package mcprelay

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	maxMessageBytes    = 16 << 20
	scanBufferBytes    = 64 << 10
	sessionHeader      = "Mcp-Session-Id"
	acceptHeader       = "application/json, text/event-stream"
	streamType         = "text/event-stream"
	codeInternal       = -32603
	codeUnparsable     = -32700
	codeInvalidRequest = -32600
	dataPrefix         = "data:"
)

var (
	// ErrStatus is the failure of a request the MCP server answered with an HTTP error.
	ErrStatus = localized.NewSentinel(clitext.McpRelayStatus, "the MCP server answered with an HTTP error")
	// ErrUnauthorized is the failure of a request the MCP server refused even after the token was renewed.
	ErrUnauthorized = localized.NewSentinel(clitext.McpRelayUnauthorized, "the MCP server refused the token even after renewal")
	// ErrStalled is the failure of a request the MCP server did not answer within the stall window.
	ErrStalled = localized.NewSentinel(clitext.McpRelayStalled, "the MCP server stopped answering")
	// ErrTooLarge is the failure of a request line larger than the relay accepts.
	ErrTooLarge = localized.NewSentinel(clitext.McpRelayTooLarge, "the request is larger than the relay accepts")
	// ErrUnreachable is the failure of a request whose MCP server could not be dialed.
	ErrUnreachable = localized.NewSentinel(clitext.McpRelayUnreachable, "the MCP server could not be reached")
	// ErrUnparsable is the failure of a request line that is not valid JSON.
	ErrUnparsable = localized.NewSentinel(clitext.McpRelayUnparsable, "the request is not valid JSON")
	// ErrInsecureRedirect is the failure of a redirect that would send the token to a non-https address.
	ErrInsecureRedirect = localized.NewSentinel(clitext.McpRelayInsecureRedirect, "the MCP server redirected the token to a non-https address")
	// ErrTooManyRedirects is the failure of a request redirected more times than the relay follows.
	ErrTooManyRedirects = localized.NewSentinel(clitext.McpRelayTooManyRedirects, "the MCP server redirected too many times")
)

const (
	defaultStall = 2 * time.Minute
	dialBudget   = 30 * time.Second
	maxRedirects = 5
)

// HeaderSource returns the headers that authorize one request, renewing the token first when renew is set.
type HeaderSource func(ctx context.Context, renew bool) (map[string]string, error)

// Config names the upstream server, where the headers come from and how a failure is worded for the provider.
type Config struct {
	URL      string
	Client   *http.Client
	Headers  HeaderSource
	Stall    time.Duration
	Describe func(err error) string
}

func (cfg Config) stall() time.Duration {
	if cfg.Stall > 0 {
		return cfg.Stall
	}
	return defaultStall
}

func (cfg Config) describe(err error) string {
	if cfg.Describe != nil {
		return cfg.Describe(err)
	}
	return err.Error()
}

type relay struct {
	cfg       Config
	sessionID string
}

// Serve reads one JSON-RPC message per line from in and writes the upstream replies to out, one per line.
func Serve(ctx context.Context, requests io.Reader, out io.Writer, cfg Config) error {
	if cfg.Client == nil {
		cfg.Client = NewClient()
	}
	reader := bufio.NewReaderSize(requests, scanBufferBytes)
	relayer := &relay{cfg: cfg}
	for {
		line, tooLong, err := readLine(reader)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		for _, reply := range relayer.dispatch(ctx, line, tooLong) {
			if _, writeErr := out.Write(append(reply, '\n')); writeErr != nil {
				return writeErr
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
	}
}

// NewClient returns the HTTP client of a relay, which ignores the proxy of the environment and follows redirects to https only.
func NewClient() *http.Client {
	dialer := &net.Dialer{Timeout: dialBudget}
	return &http.Client{
		Transport: &http.Transport{
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: dialBudget,
		},
		CheckRedirect: refuseInsecureRedirect,
	}
}

func refuseInsecureRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return ErrTooManyRedirects
	}
	if req.URL.Scheme != "https" {
		return ErrInsecureRedirect
	}
	return nil
}

func readLine(reader *bufio.Reader) ([]byte, bool, error) {
	var line []byte
	tooLong := false
	for {
		chunk, readErr := reader.ReadSlice('\n')
		if !tooLong {
			line = append(line, chunk...)
			tooLong = len(line) > maxMessageBytes
		}
		if !errors.Is(readErr, bufio.ErrBufferFull) {
			if tooLong {
				return nil, true, readErr
			}
			return line, false, readErr
		}
	}
}

func (relayer *relay) dispatch(ctx context.Context, line []byte, tooLong bool) [][]byte {
	if tooLong {
		return [][]byte{relayer.errorReply(nil, codeInvalidRequest, ErrTooLarge)}
	}
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return nil
	}
	return relayer.handle(ctx, trimmed)
}

func (relayer *relay) handle(ctx context.Context, line []byte) [][]byte {
	var message struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
	}
	if err := json.Unmarshal(line, &message); err != nil {
		return [][]byte{relayer.errorReply(nil, codeUnparsable, &failureError{kind: ErrUnparsable, cause: err})}
	}
	replies, err := relayer.exchange(ctx, line, message.ID)
	if err == nil {
		return replies
	}
	if len(message.ID) == 0 || message.Method == "" {
		return nil
	}
	return [][]byte{relayer.errorReply(message.ID, codeInternal, err)}
}

func (relayer *relay) exchange(ctx context.Context, line []byte, requestID json.RawMessage) ([][]byte, error) {
	guarded, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	watch := time.AfterFunc(relayer.cfg.stall(), func() { stop(ErrStalled) })
	defer watch.Stop()
	replies, err := relayer.reply(guarded, watch, line, requestID)
	if err != nil && errors.Is(context.Cause(guarded), ErrStalled) {
		return nil, ErrStalled
	}
	return replies, err
}

func (relayer *relay) reply(ctx context.Context, watch *time.Timer, line []byte, requestID json.RawMessage) ([][]byte, error) {
	resp, err := relayer.authorizedResponse(ctx, line)
	if err != nil {
		return nil, err
	}
	resp.Body = &watchedBody{ReadCloser: resp.Body, watch: watch, stall: relayer.cfg.stall()}
	replies, err := relayer.readReplies(resp, requestID)
	watch.Stop()
	return replies, errors.Join(err, resp.Body.Close())
}

type watchedBody struct {
	io.ReadCloser

	watch *time.Timer
	stall time.Duration
}

func (body *watchedBody) Read(buf []byte) (int, error) {
	body.watch.Reset(body.stall)
	return body.ReadCloser.Read(buf)
}

func (relayer *relay) authorizedResponse(ctx context.Context, line []byte) (*http.Response, error) {
	headers, err := relayer.cfg.Headers(ctx, false)
	if err != nil {
		return nil, err
	}
	resp, err := relayer.send(ctx, line, headers)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	if discardErr := discard(resp); discardErr != nil {
		return nil, discardErr
	}
	headers, err = relayer.cfg.Headers(ctx, true)
	if err != nil {
		return nil, err
	}
	resp, err = relayer.send(ctx, line, headers)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	return nil, errors.Join(ErrUnauthorized, discard(resp))
}

func discard(resp *http.Response) error {
	_, copyErr := io.Copy(io.Discard, resp.Body)
	return errors.Join(copyErr, resp.Body.Close())
}

func (relayer *relay) send(ctx context.Context, line []byte, headers map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, relayer.cfg.URL, bytes.NewReader(line))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", acceptHeader)
	if relayer.sessionID != "" {
		req.Header.Set(sessionHeader, relayer.sessionID)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := relayer.cfg.Client.Do(req)
	if err != nil {
		return nil, &failureError{kind: ErrUnreachable, cause: err}
	}
	return resp, nil
}

func (relayer *relay) readReplies(resp *http.Response, requestID json.RawMessage) ([][]byte, error) {
	if sessionID := resp.Header.Get(sessionHeader); sessionID != "" {
		relayer.sessionID = sessionID
	}
	if resp.StatusCode >= http.StatusMultipleChoices && resp.StatusCode != http.StatusAccepted {
		return nil, &failureError{kind: ErrStatus, cause: localized.CauseError(resp.Status)}
	}
	if resp.StatusCode == http.StatusAccepted {
		return nil, nil
	}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), streamType) {
		return readEvents(resp.Body, requestID)
	}
	return readJSON(resp.Body)
}

func readJSON(body io.Reader) ([][]byte, error) {
	var raw json.RawMessage
	err := json.NewDecoder(io.LimitReader(body, maxMessageBytes)).Decode(&raw)
	if errors.Is(err, io.EOF) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return nil, err
	}
	return [][]byte{compact.Bytes()}, nil
}

func readEvents(body io.Reader, requestID json.RawMessage) ([][]byte, error) {
	var replies [][]byte
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, scanBufferBytes), maxMessageBytes)
	for scanner.Scan() {
		data, ok := strings.CutPrefix(scanner.Text(), dataPrefix)
		if !ok {
			continue
		}
		payload := strings.TrimSpace(data)
		if payload == "" {
			continue
		}
		replies = append(replies, []byte(payload))
		if answers([]byte(payload), requestID) {
			break
		}
	}
	return replies, scanner.Err()
}

func answers(payload []byte, requestID json.RawMessage) bool {
	if len(requestID) == 0 {
		return false
	}
	var message struct {
		ID json.RawMessage `json:"id"`
	}
	if err := json.Unmarshal(payload, &message); err != nil {
		return false
	}
	return bytes.Equal(message.ID, requestID)
}

func (relayer *relay) errorReply(requestID json.RawMessage, code int, cause error) []byte {
	if len(requestID) == 0 {
		requestID = json.RawMessage("null")
	}
	reply, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      requestID,
		"error":   map[string]any{"code": code, "message": relayer.cfg.describe(cause)},
	})
	if err != nil {
		return nil
	}
	return reply
}
