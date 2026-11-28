package issuewebhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const testSecret = "0123456789abcdef-test"

const testDelivery = "72d3162e-cc78-11e3-81ab-4c9d0e5ecb3d"

func testNow() time.Time { return time.Date(2026, 11, 1, 9, 10, 0, 0, time.UTC) }

const openedIssue = `{"action":"opened","issue":{"number":7,"title":"t","body":"hello @alice","html_url":"https://github.com/Herrscherd/herrscher/issues/7","state":"open","user":{"login":"bob","id":3,"type":"User"},"author_association":"MEMBER","labels":[{"name":"ready"}],"created_at":"2026-11-01T09:00:00Z","updated_at":"2026-11-01T09:00:00Z"},"repository":{"html_url":"https://github.com/Herrscherd/herrscher"}}`

type recorder struct {
	events []Event
	fail   error
}

func (r *recorder) Dispatch(event Event) error {
	r.events = append(r.events, event)
	return r.fail
}

type blockingDispatcher struct {
	entered chan struct{}
	release chan struct{}
}

func (b *blockingDispatcher) Dispatch(Event) error {
	b.entered <- struct{}{}
	<-b.release
	return nil
}

func newTestHandler(t *testing.T, dispatcher Dispatcher) http.Handler {
	t.Helper()
	return newTestHandlerAt(t, dispatcher, func() time.Time { return testNow() })
}

func newTestHandlerAt(t *testing.T, dispatcher Dispatcher, now func() time.Time) http.Handler {
	t.Helper()
	cfg, err := ParseConfig("127.0.0.1:8787", testSecret)
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(cfg, dispatcher, slog.New(slog.DiscardHandler), now)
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
	return deliverAs(t, h, method, event, testDelivery, body, signature)
}

func deliverAs(t *testing.T, h http.Handler, method, event, deliveryID string, body []byte, signature string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), method, Path, bytes.NewReader(body))
	if event != "" {
		req.Header.Set(eventHeader, event)
	}
	if deliveryID != "" {
		req.Header.Set(deliveryHeader, deliveryID)
	}
	if signature != "" {
		req.Header.Set(signatureHeader, signature)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func signedDelivery(t *testing.T, h http.Handler, event, body string) *httptest.ResponseRecorder {
	t.Helper()
	return deliver(t, h, http.MethodPost, event, []byte(body), sign(t, testSecret, []byte(body)))
}

func TestSignedIssueIsDispatched(t *testing.T) {
	rec := &recorder{}
	res := signedDelivery(t, newTestHandler(t, rec), "issues", openedIssue)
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

func TestDeliveryWithoutIDIsRefused(t *testing.T) {
	rec := &recorder{}
	res := deliverAs(t, newTestHandler(t, rec), http.MethodPost, "issues", "", []byte(openedIssue), sign(t, testSecret, []byte(openedIssue)))
	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", res.Code)
	}
	if len(rec.events) != 0 {
		t.Fatal("a delivery without an id dispatched")
	}
}

func TestPingAndUnknownEventsAreAcknowledgedWithoutDispatch(t *testing.T) {
	for _, event := range []string{"ping", "push", ""} {
		rec := &recorder{}
		body := `{"zen":"keep it logically awesome"}`
		res := signedDelivery(t, newTestHandler(t, rec), event, body)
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
			res := signedDelivery(t, newTestHandler(t, rec), "issues", body)
			if res.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want 204", res.Code)
			}
			if len(rec.events) != 0 {
				t.Fatalf("dispatched %d events", len(rec.events))
			}
		})
	}
}

func commentDelivery(association, issueExtra string) string {
	return `{"action":"created","issue":{"number":7,"title":"t","body":"issue body","html_url":"https://github.com/Herrscherd/herrscher/issues/7","state":"open",` + issueExtra + `"user":{"login":"bob","id":3,"type":"User"},"author_association":"COLLABORATOR","labels":[],"created_at":"2026-11-01T09:00:00Z","updated_at":"2026-11-01T09:00:00Z"},"comment":{"body":"ping @alice","user":{"login":"carol","id":4,"type":"User"},"author_association":"` + association + `","created_at":"2026-11-01T09:05:00Z"},"repository":{"html_url":"https://github.com/Herrscherd/herrscher"}}`
}

func TestCreatedCommentCarriesItsTextAndTheIssueBody(t *testing.T) {
	rec := &recorder{}
	res := signedDelivery(t, newTestHandler(t, rec), "issue_comment", commentDelivery("MEMBER", ""))
	if res.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", res.Code)
	}
	if len(rec.events) != 1 || len(rec.events[0].Texts) != 2 || rec.events[0].Texts[0] != "ping @alice" || rec.events[0].Texts[1] != "issue body" {
		t.Fatalf("events = %+v", rec.events)
	}
}

func TestCommentFromAnUntrustedAuthorIsNotDispatched(t *testing.T) {
	for _, association := range []string{"NONE", "CONTRIBUTOR", "FIRST_TIME_CONTRIBUTOR", "FIRST_TIMER", "OTHER", ""} {
		t.Run(association, func(t *testing.T) {
			rec := &recorder{}
			res := signedDelivery(t, newTestHandler(t, rec), "issue_comment", commentDelivery(association, ""))
			if res.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want 204", res.Code)
			}
			if len(rec.events) != 0 {
				t.Fatalf("an untrusted commenter dispatched %d events", len(rec.events))
			}
		})
	}
}

func TestCommentOnAPullRequestIsNotDispatched(t *testing.T) {
	rec := &recorder{}
	res := signedDelivery(t, newTestHandler(t, rec), "issue_comment", commentDelivery("MEMBER", `"pull_request":{"url":"x"},`))
	if res.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", res.Code)
	}
	if len(rec.events) != 0 {
		t.Fatal("a comment on a pull request dispatched")
	}
}

func TestStaleIssueIsAcknowledgedWithoutEffect(t *testing.T) {
	rec := &recorder{}
	late := func() time.Time { return testNow().Add(time.Hour + time.Second) }
	res := signedDelivery(t, newTestHandlerAt(t, rec, late), "issues", openedIssue)
	if res.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", res.Code)
	}
	if len(rec.events) != 0 {
		t.Fatal("a stale issue dispatched")
	}
}

func TestStaleCommentIsAcknowledgedWithoutEffect(t *testing.T) {
	rec := &recorder{}
	late := func() time.Time { return testNow().Add(time.Hour + time.Minute) }
	res := signedDelivery(t, newTestHandlerAt(t, rec, late), "issue_comment", commentDelivery("MEMBER", ""))
	if res.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", res.Code)
	}
	if len(rec.events) != 0 {
		t.Fatal("a stale comment dispatched")
	}
}

func TestRepeatedDeliveryIsDispatchedOnce(t *testing.T) {
	rec := &recorder{}
	h := newTestHandler(t, rec)
	body := []byte(openedIssue)
	signature := sign(t, testSecret, body)
	first := deliverAs(t, h, http.MethodPost, "issues", "same-id", body, signature)
	second := deliverAs(t, h, http.MethodPost, "issues", "same-id", body, signature)
	if first.Code != http.StatusAccepted || second.Code != http.StatusAccepted {
		t.Fatalf("statuses = %d, %d, want 202, 202", first.Code, second.Code)
	}
	if len(rec.events) != 1 {
		t.Fatalf("events = %d, want 1", len(rec.events))
	}
}

func TestFailedDispatchReleasesTheDeliveryForRetry(t *testing.T) {
	rec := &recorder{fail: errors.New("refused")}
	h := newTestHandler(t, rec)
	body := []byte(openedIssue)
	signature := sign(t, testSecret, body)
	if res := deliverAs(t, h, http.MethodPost, "issues", "retry-id", body, signature); res.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", res.Code)
	}
	rec.fail = nil
	if res := deliverAs(t, h, http.MethodPost, "issues", "retry-id", body, signature); res.Code != http.StatusAccepted {
		t.Fatalf("retry status = %d, want 202", res.Code)
	}
	if len(rec.events) != 2 {
		t.Fatalf("events = %d, want the retry dispatched", len(rec.events))
	}
}

func TestDeliveryLogForgetsEntriesPastTheirAgeAndRefusesWhenFull(t *testing.T) {
	current := testNow()
	log := newDeliveryLog(func() time.Time { return current }, 2, time.Hour)
	if err := log.reserve("a"); err != nil {
		t.Fatal(err)
	}
	if err := log.reserve("b"); err != nil {
		t.Fatal(err)
	}
	if err := log.reserve("c"); !errors.Is(err, errDeliveryLogFull) {
		t.Fatalf("third reserve = %v, want the log full", err)
	}
	if err := log.reserve("a"); !errors.Is(err, errDuplicateDelivery) {
		t.Fatalf("repeat reserve = %v, want a duplicate", err)
	}
	current = current.Add(time.Hour)
	if err := log.reserve("c"); err != nil {
		t.Fatalf("reserve after the ttl = %v, want room again", err)
	}
}

func TestInFlightLimitAnswersServiceUnavailable(t *testing.T) {
	dispatcher := &blockingDispatcher{entered: make(chan struct{}, maxInFlight), release: make(chan struct{})}
	h := newTestHandler(t, dispatcher)
	body := []byte(openedIssue)
	signature := sign(t, testSecret, body)
	var wg sync.WaitGroup
	for index := range maxInFlight {
		wg.Go(func() {
			deliverAs(t, h, http.MethodPost, "issues", "busy-"+strconv.Itoa(index), body, signature)
		})
	}
	for range maxInFlight {
		<-dispatcher.entered
	}
	res := deliverAs(t, h, http.MethodPost, "issues", "overflow", body, signature)
	close(dispatcher.release)
	wg.Wait()
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 beyond %d requests in flight", res.Code, maxInFlight)
	}
}

func TestOnlyPostOnThePathIsServed(t *testing.T) {
	res := deliver(t, newTestHandler(t, &recorder{}), http.MethodGet, "issues", nil, "")
	if res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", res.Code)
	}
}

func TestMalformedOrMissingSignatureNeverTakesAnInFlightSlot(t *testing.T) {
	dispatcher := &blockingDispatcher{entered: make(chan struct{}, maxInFlight), release: make(chan struct{})}
	h := newTestHandler(t, dispatcher)
	body := []byte(openedIssue)
	signature := sign(t, testSecret, body)
	var wg sync.WaitGroup
	for index := range maxInFlight {
		wg.Go(func() {
			deliverAs(t, h, http.MethodPost, "issues", "busy-"+strconv.Itoa(index), body, signature)
		})
	}
	for range maxInFlight {
		<-dispatcher.entered
	}
	defer wg.Wait()
	defer close(dispatcher.release)
	for _, header := range []string{"", "sha256=", "sha1=" + strings.Repeat("a", 64), "sha256=" + strings.Repeat("a", 63), "sha256=" + strings.Repeat("z", 64)} {
		res := deliverAs(t, h, http.MethodPost, "issues", "unsigned", body, header)
		if res.Code != http.StatusUnauthorized {
			t.Fatalf("signature %q: status = %d, want 401 even with every slot busy", header, res.Code)
		}
	}
}

func TestUnavailableDispatchAnswers503AndReleasesTheDelivery(t *testing.T) {
	rec := &recorder{fail: ErrUnavailable}
	h := newTestHandler(t, rec)
	body := []byte(openedIssue)
	signature := sign(t, testSecret, body)
	if res := deliverAs(t, h, http.MethodPost, "issues", "closed-id", body, signature); res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", res.Code)
	}
	rec.fail = nil
	if res := deliverAs(t, h, http.MethodPost, "issues", "closed-id", body, signature); res.Code != http.StatusAccepted {
		t.Fatalf("retry status = %d, want 202 once the delivery is released", res.Code)
	}
}
