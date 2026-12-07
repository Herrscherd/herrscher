package mcprelay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	initializeLine = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`
	listLine       = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
	notifyLine     = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	goodAuth       = "Bearer good"
	staleAuth      = "Bearer stale"
	sessionID      = "upstream-session-1"
)

type fakeUpstream struct {
	server       *httptest.Server
	hits         atomic.Int32
	sessionsSeen []string
	streamReply  bool
	stallFirst   atomic.Bool
	keepOpen     atomic.Bool
	release      chan struct{}
}

func writeBody(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := io.WriteString(w, body); err != nil {
		t.Errorf("write fake reply: %v", err)
	}
}

func flush(t *testing.T, w http.ResponseWriter) {
	t.Helper()
	if err := http.NewResponseController(w).Flush(); err != nil {
		t.Errorf("flush fake reply: %v", err)
	}
}

func newFakeUpstream(t *testing.T) *fakeUpstream {
	t.Helper()
	upstream := &fakeUpstream{release: make(chan struct{})}
	upstream.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstream.hits.Add(1)
		if r.Header.Get("Authorization") != goodAuth {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if upstream.stallFirst.CompareAndSwap(true, false) {
			<-upstream.release
			return
		}
		upstream.sessionsSeen = append(upstream.sessionsSeen, r.Header.Get(sessionHeader))
		var message struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(message.ID) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set(sessionHeader, sessionID)
		if upstream.keepOpen.CompareAndSwap(true, false) {
			w.Header().Set("Content-Type", "text/event-stream")
			writeBody(t, w, "data: {\"jsonrpc\":\"2.0\",\"id\":"+string(message.ID)+",\"result\":{\"open\":true}}\n\n")
			flush(t, w)
			<-upstream.release
			return
		}
		if upstream.streamReply {
			w.Header().Set("Content-Type", "text/event-stream")
			writeBody(t, w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":"+string(message.ID)+",\"result\":{\"streamed\":true}}\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		writeBody(t, w, `{"jsonrpc":"2.0","id":`+string(message.ID)+`,"result":{"method":"`+message.Method+`"}}`)
	}))
	t.Cleanup(upstream.server.Close)
	t.Cleanup(func() { close(upstream.release) })
	return upstream
}

func headersFixed(headers map[string]string) HeaderSource {
	return func(context.Context, bool) (map[string]string, error) {
		return headers, nil
	}
}

func headersRenewing(stale, fresh string, renewals *atomic.Int32) HeaderSource {
	return func(_ context.Context, renew bool) (map[string]string, error) {
		if !renew {
			return map[string]string{"Authorization": stale}, nil
		}
		renewals.Add(1)
		return map[string]string{"Authorization": fresh}, nil
	}
}

func runGuarded(t *testing.T, input string, cfg Config) []string {
	t.Helper()
	type outcome struct {
		lines []string
		err   error
	}
	done := make(chan outcome, 1)
	go func() {
		var out bytes.Buffer
		err := Serve(context.Background(), strings.NewReader(input), &out, cfg)
		done <- outcome{splitLines(out.String()), err}
	}()
	select {
	case result := <-done:
		if result.err != nil {
			t.Fatalf("Serve: %v", result.err)
		}
		return result.lines
	case <-time.After(5 * time.Second):
		t.Fatal("the relay still waits after 5s: its stall timer did not fire")
		return nil
	}
}

func run(t *testing.T, input string, cfg Config) []string {
	t.Helper()
	var out bytes.Buffer
	if err := Serve(t.Context(), strings.NewReader(input), &out, cfg); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	return splitLines(out.String())
}

func splitLines(text string) []string {
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestRelayCarriesTheOwnerHeaderAndKeepsTheUpstreamSession(t *testing.T) {
	upstream := newFakeUpstream(t)
	lines := run(t, initializeLine+"\n"+listLine+"\n", Config{URL: upstream.server.URL, Headers: headersFixed(map[string]string{"Authorization": goodAuth})})
	if len(lines) != 2 || !strings.Contains(lines[0], `"id":1`) || !strings.Contains(lines[1], `"id":2`) {
		t.Fatalf("replies = %q, want one reply per request", lines)
	}
	if len(upstream.sessionsSeen) != 2 || upstream.sessionsSeen[0] != "" || upstream.sessionsSeen[1] != sessionID {
		t.Fatalf("Mcp-Session-Id sent = %q, want none then the id the upstream gave", upstream.sessionsSeen)
	}
}

func TestRelayRenewsTheTokenOnceWhenTheUpstreamRefusesIt(t *testing.T) {
	upstream := newFakeUpstream(t)
	var renewals atomic.Int32
	lines := run(t, listLine+"\n", Config{URL: upstream.server.URL, Headers: headersRenewing(staleAuth, goodAuth, &renewals)})
	if len(lines) != 1 || !strings.Contains(lines[0], `"result"`) {
		t.Fatalf("replies = %q, want the renewed request to succeed", lines)
	}
	if renewals.Load() != 1 {
		t.Fatalf("renewals = %d, want exactly one", renewals.Load())
	}
	if upstream.hits.Load() != 2 {
		t.Fatalf("upstream hits = %d, want the refused request and its retry", upstream.hits.Load())
	}
}

func TestRelayAnswersWithAnErrorWhenRenewalIsStillRefused(t *testing.T) {
	upstream := newFakeUpstream(t)
	var renewals atomic.Int32
	lines := run(t, listLine+"\n", Config{URL: upstream.server.URL, Headers: headersRenewing(staleAuth, staleAuth, &renewals)})
	if len(lines) != 1 || !strings.Contains(lines[0], `"id":2`) || !strings.Contains(lines[0], `"error"`) {
		t.Fatalf("replies = %q, want an error reply carrying the request id", lines)
	}
	if renewals.Load() != 1 {
		t.Fatalf("renewals = %d, want one renewal and no loop", renewals.Load())
	}
}

func TestRelayReportsAProviderOutageAsAnErrorReply(t *testing.T) {
	upstream := newFakeUpstream(t)
	upstream.server.Close()
	lines := run(t, listLine+"\n", Config{URL: upstream.server.URL, Headers: headersFixed(map[string]string{"Authorization": goodAuth})})
	if len(lines) != 1 || !strings.Contains(lines[0], `"id":2`) || !strings.Contains(lines[0], `"code":-32603`) {
		t.Fatalf("replies = %q, want an internal error carrying the request id", lines)
	}
}

func TestRelayNeverSendsARequestWhoseHeadersAreRefused(t *testing.T) {
	upstream := newFakeUpstream(t)
	refused := func(context.Context, bool) (map[string]string, error) {
		return nil, errors.New("mcp header refused: the server is not signed in for this session")
	}
	lines := run(t, listLine+"\n", Config{URL: upstream.server.URL, Headers: refused})
	if upstream.hits.Load() != 0 {
		t.Fatalf("upstream hits = %d, want none when the daemon refuses the headers", upstream.hits.Load())
	}
	if len(lines) != 1 || !strings.Contains(lines[0], `"id":2`) {
		t.Fatalf("replies = %q, want an error reply carrying the request id", lines)
	}
}

func TestRelayStaysSilentForNotifications(t *testing.T) {
	upstream := newFakeUpstream(t)
	lines := run(t, notifyLine+"\n", Config{URL: upstream.server.URL, Headers: headersFixed(map[string]string{"Authorization": goodAuth})})
	if len(lines) != 0 {
		t.Fatalf("replies = %q, want none for a notification", lines)
	}
}

func TestRelayUnwrapsEventStreamReplies(t *testing.T) {
	upstream := newFakeUpstream(t)
	upstream.streamReply = true
	lines := run(t, listLine+"\n", Config{URL: upstream.server.URL, Headers: headersFixed(map[string]string{"Authorization": goodAuth})})
	if len(lines) != 1 || lines[0] != `{"jsonrpc":"2.0","id":2,"result":{"streamed":true}}` {
		t.Fatalf("replies = %q, want the streamed message as one line", lines)
	}
}

func TestRelayAnswersAStalledUpstreamAndServesTheNextRequest(t *testing.T) {
	upstream := newFakeUpstream(t)
	upstream.stallFirst.Store(true)
	cfg := Config{URL: upstream.server.URL, Headers: headersFixed(map[string]string{"Authorization": goodAuth}), Stall: 200 * time.Millisecond}
	lines := runGuarded(t, listLine+"\n"+`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`+"\n", cfg)
	if len(lines) != 2 || !strings.Contains(lines[0], `"id":2`) || !strings.Contains(lines[0], `"error"`) || !strings.Contains(lines[1], `"id":3`) || !strings.Contains(lines[1], `"result"`) {
		t.Fatalf("replies = %q, want an error for the stalled request then the answer to the next one", lines)
	}
}

func TestRelayTimesTheStallFromEachReadUntilTheFirstBytes(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		flush(t, w)
		time.Sleep(200 * time.Millisecond)
		writeBody(t, w, `{"jsonrpc":"2.0","id":2,"result":{"late":true}}`)
	}))
	t.Cleanup(upstream.Close)
	cfg := Config{URL: upstream.URL, Headers: headersFixed(map[string]string{"Authorization": goodAuth}), Stall: 300 * time.Millisecond}
	lines := runGuarded(t, listLine+"\n", cfg)
	if len(lines) != 1 || !strings.Contains(lines[0], `"late":true`) {
		t.Fatalf("replies = %q, want the body that arrived after the stall window of the headers", lines)
	}
}

func TestRelayAnswersASilenceAfterTheFirstBytesAndServesTheNextRequest(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var message struct {
			ID json.RawMessage `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if string(message.ID) == "2" {
			writeBody(t, w, `{"jsonrpc":"2.0","id":2,`)
			flush(t, w)
			<-release
			return
		}
		writeBody(t, w, `{"jsonrpc":"2.0","id":`+string(message.ID)+`,"result":{"next":true}}`)
	}))
	t.Cleanup(upstream.Close)
	t.Cleanup(func() { close(release) })
	cfg := Config{URL: upstream.URL, Headers: headersFixed(map[string]string{"Authorization": goodAuth}), Stall: 200 * time.Millisecond}
	lines := runGuarded(t, listLine+"\n"+`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`+"\n", cfg)
	if len(lines) != 2 || !strings.Contains(lines[0], `"id":2`) || !strings.Contains(lines[0], `"error"`) || !strings.Contains(lines[1], `"id":3`) || !strings.Contains(lines[1], `"next":true`) {
		t.Fatalf("replies = %q, want an error for the request silent after its first bytes then the answer to the next one", lines)
	}
}

func TestRelayDoesNotCutASlowBodyThatKeepsProgressing(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		for _, piece := range []string{`{"jsonrpc":"2.0",`, `"id":2,`, `"result":{"steady":true}}`} {
			time.Sleep(150 * time.Millisecond)
			writeBody(t, w, piece)
			flush(t, w)
		}
	}))
	t.Cleanup(upstream.Close)
	cfg := Config{URL: upstream.URL, Headers: headersFixed(map[string]string{"Authorization": goodAuth}), Stall: 300 * time.Millisecond}
	lines := runGuarded(t, listLine+"\n", cfg)
	if len(lines) != 1 || !strings.Contains(lines[0], `"steady":true`) {
		t.Fatalf("replies = %q, want the whole body although its total time exceeds the stall window", lines)
	}
}

func TestRelayKeepsAnAnswerWhoseStreamStaysOpen(t *testing.T) {
	upstream := newFakeUpstream(t)
	upstream.keepOpen.Store(true)
	cfg := Config{URL: upstream.server.URL, Headers: headersFixed(map[string]string{"Authorization": goodAuth}), Stall: 200 * time.Millisecond}
	lines := runGuarded(t, listLine+"\n"+`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`+"\n", cfg)
	if len(lines) != 2 || !strings.Contains(lines[0], `"open":true`) || strings.Contains(lines[0], `"error"`) || !strings.Contains(lines[1], `"id":3`) {
		t.Fatalf("replies = %q, want the answer read from the open stream then the next answer", lines)
	}
}

func TestRelayClosesTheStreamOnceItsAnswerIsRead(t *testing.T) {
	closed := make(chan struct{})
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		writeBody(t, w, "data: {\"jsonrpc\":\"2.0\",\"id\":2,\"result\":{\"open\":true}}\n\n")
		flush(t, w)
		select {
		case <-r.Context().Done():
			close(closed)
		case <-release:
		}
	}))
	t.Cleanup(upstream.Close)
	t.Cleanup(func() { close(release) })
	cfg := Config{URL: upstream.URL, Headers: headersFixed(map[string]string{"Authorization": goodAuth})}
	lines := runGuarded(t, listLine+"\n", cfg)
	if len(lines) != 1 || !strings.Contains(lines[0], `"open":true`) {
		t.Fatalf("replies = %q, want the answer read from the open stream", lines)
	}
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("the relay kept the stream open after its answer: the response body was not closed")
	}
}

func TestRelayRejectsAnUnparsableLineWithoutStopping(t *testing.T) {
	upstream := newFakeUpstream(t)
	lines := run(t, "{not json\n"+listLine+"\n", Config{URL: upstream.server.URL, Headers: headersFixed(map[string]string{"Authorization": goodAuth})})
	if len(lines) != 2 || !strings.Contains(lines[0], `"code":-32700`) || !strings.Contains(lines[1], `"id":2`) {
		t.Fatalf("replies = %q, want a parse error then the answer to the next request", lines)
	}
}

func TestRelayAnswersAnOversizedRequestAndServesTheNext(t *testing.T) {
	upstream := newFakeUpstream(t)
	oversized := `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"pad":"` + strings.Repeat("x", maxMessageBytes) + `"}}`
	lines := run(t, oversized+"\n"+listLine+"\n", Config{URL: upstream.server.URL, Headers: headersFixed(map[string]string{"Authorization": goodAuth})})
	if len(lines) != 2 || !strings.Contains(lines[0], `"code":-32600`) || !strings.Contains(lines[1], `"id":2`) || !strings.Contains(lines[1], `"result"`) {
		t.Fatalf("replies = %d lines, want an error for the oversized request then the answer to the next one", len(lines))
	}
	if upstream.hits.Load() != 1 {
		t.Fatalf("upstream hits = %d, want only the next request forwarded", upstream.hits.Load())
	}
}

func TestRelayClientNeverUsesAProxyFromTheEnvironment(t *testing.T) {
	transport, ok := NewClient().Transport.(*http.Transport)
	if !ok {
		t.Fatal("the relay client has no HTTP transport")
	}
	if transport.Proxy != nil {
		t.Fatal("the relay client reads a proxy from the environment, the token would pass through it")
	}
}

func TestRelayRefusesARedirectToAPlainHTTPAddress(t *testing.T) {
	elsewhere := newFakeUpstream(t)
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.server.URL, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirector.Close)
	lines := run(t, listLine+"\n", Config{URL: redirector.URL, Headers: headersFixed(map[string]string{"Authorization": goodAuth})})
	if len(lines) != 1 || !strings.Contains(lines[0], `"id":2`) || !strings.Contains(lines[0], `"code":-32603`) {
		t.Fatalf("replies = %q, want an error reply for the refused redirect", lines)
	}
	if elsewhere.hits.Load() != 0 {
		t.Fatalf("the redirect target received %d requests, want none", elsewhere.hits.Load())
	}
}
