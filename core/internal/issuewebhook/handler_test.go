package issuewebhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const testSecret = "0123456789abcdef-test"

const openedIssue = `{"action":"opened","issue":{"number":7,"title":"t","body":"hello @alice","html_url":"https://github.com/Herrscherd/herrscher/issues/7","state":"open","user":{"login":"bob","id":3,"type":"User"},"author_association":"MEMBER","labels":[{"name":"ready"}],"created_at":"2026-11-01T09:00:00Z","updated_at":"2026-11-01T09:00:00Z"},"repository":{"html_url":"https://github.com/Herrscherd/herrscher"}}`

type recorder struct {
	events []Event
	fail   error
}

func (r *recorder) Dispatch(_ context.Context, event Event) error {
	r.events = append(r.events, event)
	return r.fail
}

func newTestHandler(t *testing.T, rec *recorder) http.Handler {
	t.Helper()
	cfg, err := ParseConfig("127.0.0.1:8787", testSecret)
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(cfg, rec, slog.New(slog.DiscardHandler))
}

func sign(t *testing.T, secret string, body []byte) string {
	t.Helper()
	mac := hmac.New(sha256.New, []byte(secret))
	if _, err := mac.Write(body); err != nil {
		t.Fatal(err)
	}
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func deliver(t *testing.T, h http.Handler, method, event string, body []byte, signature string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), method, Path, bytes.NewReader(body))
	if event != "" {
		req.Header.Set("X-Github-Event", event)
	}
	if signature != "" {
		req.Header.Set("X-Hub-Signature-256", signature)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSignedIssueIsDispatched(t *testing.T) {
	rec := &recorder{}
	res := deliver(t, newTestHandler(t, rec), http.MethodPost, "issues", []byte(openedIssue), sign(t, testSecret, []byte(openedIssue)))
	if res.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", res.Code)
	}
	if len(rec.events) != 1 {
		t.Fatalf("events = %d, want 1", len(rec.events))
	}
	event := rec.events[0]
	if event.Repo.String() != "github.com/Herrscherd/herrscher" || event.Issue.Ref.Number() != 7 {
		t.Fatalf("event repo %q number %d", event.Repo.String(), event.Issue.Ref.Number())
	}
	if len(event.Issue.Labels) != 1 || event.Issue.Labels[0] != "ready" {
		t.Fatalf("labels = %v", event.Issue.Labels)
	}
	if event.Issue.Author.Association != contracts.AssociationMember || event.Issue.Author.Login != "bob" {
		t.Fatalf("author = %+v", event.Issue.Author)
	}
	if len(event.Texts) != 1 || event.Texts[0] != "hello @alice" {
		t.Fatalf("texts = %q", event.Texts)
	}
}

func TestBadSignatureIsRefusedWithoutDispatch(t *testing.T) {
	wrongDigest := sign(t, "another-secret-value", []byte(openedIssue))
	tests := map[string]string{
		"missing":         "",
		"wrong secret":    wrongDigest,
		"no sha256 tag":   strings.TrimPrefix(sign(t, testSecret, []byte(openedIssue)), "sha256="),
		"not hexadecimal": "sha256=zz",
	}
	for name, signature := range tests {
		t.Run(name, func(t *testing.T) {
			rec := &recorder{}
			res := deliver(t, newTestHandler(t, rec), http.MethodPost, "issues", []byte(openedIssue), signature)
			if res.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", res.Code)
			}
			if len(rec.events) != 0 {
				t.Fatalf("an unsigned delivery dispatched %d events", len(rec.events))
			}
			if strings.Contains(res.Body.String(), testSecret) {
				t.Fatal("the response carries the secret")
			}
		})
	}
}

func TestOversizedBodyIsRefused(t *testing.T) {
	body := []byte(strings.Repeat(" ", 1<<20+1))
	rec := &recorder{}
	res := deliver(t, newTestHandler(t, rec), http.MethodPost, "issues", body, sign(t, testSecret, body))
	if res.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", res.Code)
	}
	if len(rec.events) != 0 {
		t.Fatalf("an oversized delivery dispatched %d events", len(rec.events))
	}
}

func TestPingAndUnknownEventsAreAcknowledgedWithoutDispatch(t *testing.T) {
	for _, event := range []string{"ping", "push", ""} {
		rec := &recorder{}
		body := []byte(`{"zen":"keep it logically awesome"}`)
		res := deliver(t, newTestHandler(t, rec), http.MethodPost, event, body, sign(t, testSecret, body))
		if res.Code != http.StatusNoContent {
			t.Fatalf("event %q: status = %d, want 204", event, res.Code)
		}
		if len(rec.events) != 0 {
			t.Fatalf("event %q dispatched %d events", event, len(rec.events))
		}
	}
}

func TestIgnoredIssueShapesAreNotDispatched(t *testing.T) {
	closed := strings.Replace(openedIssue, `"state":"open"`, `"state":"closed"`, 1)
	pullRequest := strings.Replace(openedIssue, `"labels"`, `"pull_request":{"url":"x"},"labels"`, 1)
	unlisted := strings.Replace(openedIssue, `"action":"opened"`, `"action":"closed"`, 1)
	tests := map[string]string{"closed issue": closed, "pull request": pullRequest, "closing action": unlisted}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			rec := &recorder{}
			res := deliver(t, newTestHandler(t, rec), http.MethodPost, "issues", []byte(body), sign(t, testSecret, []byte(body)))
			if res.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want 204", res.Code)
			}
			if len(rec.events) != 0 {
				t.Fatalf("dispatched %d events", len(rec.events))
			}
		})
	}
}

func TestCreatedCommentCarriesItsTextAndTheIssueBody(t *testing.T) {
	comment := `{"action":"created","issue":{"number":7,"title":"t","body":"issue body","html_url":"https://github.com/Herrscherd/herrscher/issues/7","state":"open","user":{"login":"bob","id":3,"type":"User"},"author_association":"COLLABORATOR","labels":[],"created_at":"2026-11-01T09:00:00Z","updated_at":"2026-11-01T09:00:00Z"},"comment":{"body":"ping @alice"},"repository":{"html_url":"https://github.com/Herrscherd/herrscher"}}`
	rec := &recorder{}
	res := deliver(t, newTestHandler(t, rec), http.MethodPost, "issue_comment", []byte(comment), sign(t, testSecret, []byte(comment)))
	if res.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", res.Code)
	}
	if len(rec.events) != 1 || len(rec.events[0].Texts) != 2 || rec.events[0].Texts[0] != "ping @alice" || rec.events[0].Texts[1] != "issue body" {
		t.Fatalf("events = %+v", rec.events)
	}
}

func TestDispatchFailureIsReportedWithoutDetail(t *testing.T) {
	rec := &recorder{fail: context.Canceled}
	res := deliver(t, newTestHandler(t, rec), http.MethodPost, "issues", []byte(openedIssue), sign(t, testSecret, []byte(openedIssue)))
	if res.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", res.Code)
	}
}

func TestOnlyPostOnThePathIsServed(t *testing.T) {
	res := deliver(t, newTestHandler(t, &recorder{}), http.MethodGet, "issues", nil, "")
	if res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", res.Code)
	}
}
