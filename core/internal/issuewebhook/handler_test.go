package issuewebhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

const (
	testSecret     = "0123456789abcdef-test"
	testDelivery   = "72d3162e-cc78-11e3-81ab-4c9d0e5ecb3d"
	testRoute      = "/hooks/test"
	testEvent      = "announce"
	eventHeader    = "X-Test-Event"
	deliveryHeader = "X-Test-Delivery"
	signatureHdr   = "X-Test-Signature"
	announcedIssue = `{"repo":"https://forge.example.test/Herrscherd/herrscher","number":7,"stamp":"2026-11-01T09:00:00Z"}`
)

func testNow() time.Time { return time.Date(2026, 11, 1, 9, 10, 0, 0, time.UTC) }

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

type fakeDelivery struct {
	Repo    string    `json:"repo"`
	Number  int       `json:"number"`
	Stamp   time.Time `json:"stamp"`
	Ignored bool      `json:"ignored"`
}

func fakeParse(event string, body []byte) (contracts.IssueAnnouncement, bool, error) {
	if event != testEvent {
		return contracts.IssueAnnouncement{}, false, nil
	}
	var received fakeDelivery
	if err := json.Unmarshal(body, &received); err != nil {
		return contracts.IssueAnnouncement{}, false, err
	}
	if received.Ignored {
		return contracts.IssueAnnouncement{}, false, nil
	}
	repo, err := contracts.ParseRepoRef(received.Repo)
	if err != nil {
		return contracts.IssueAnnouncement{}, false, err
	}
	ref, err := contracts.NewIssueRef(repo, received.Number)
	if err != nil {
		return contracts.IssueAnnouncement{}, false, err
	}
	return contracts.IssueAnnouncement{
		Repo:  repo,
		Issue: contracts.Issue{Ref: ref, Title: "t", Body: "hello @alice", Labels: []string{"ready"}},
		Texts: []string{"hello @alice"},
		Stamp: received.Stamp,
	}, true, nil
}

func testWebhook() *contracts.IssueWebhook {
	return &contracts.IssueWebhook{
		Route:           testRoute,
		EventHeader:     eventHeader,
		DeliveryHeader:  deliveryHeader,
		SignatureHeader: signatureHdr,
		SignaturePrefix: "sha256=",
		Parse:           fakeParse,
	}
}

func newTestHandler(t *testing.T, announce func(Event) error) http.Handler {
	t.Helper()
	return newTestHandlerAt(t, announce, testNow)
}

func newTestHandlerAt(t *testing.T, announce func(Event) error, now func() time.Time) http.Handler {
	t.Helper()
	cfg, err := ParseConfig("127.0.0.1:8787", testSecret)
	if err != nil {
		t.Fatal(err)
	}
	h, err := newHandler(testWebhook(), cfg, announce, slog.New(slog.DiscardHandler), now)
	if err != nil {
		t.Fatal(err)
	}
	return h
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
	req := httptest.NewRequestWithContext(context.Background(), method, testRoute, bytes.NewReader(body))
	if event != "" {
		req.Header.Set(eventHeader, event)
	}
	if deliveryID != "" {
		req.Header.Set(deliveryHeader, deliveryID)
	}
	if signature != "" {
		req.Header.Set(signatureHdr, signature)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func signedDelivery(t *testing.T, h http.Handler, event, body string) *httptest.ResponseRecorder {
	t.Helper()
	return deliver(t, h, http.MethodPost, event, []byte(body), sign(t, testSecret, []byte(body)))
}

func TestSignedAnnouncementIsDispatched(t *testing.T) {
	rec := &recorder{}
	res := signedDelivery(t, newTestHandler(t, rec.Dispatch), testEvent, announcedIssue)
	if res.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", res.Code)
	}
	if len(rec.events) != 1 {
		t.Fatalf("events = %d, want 1", len(rec.events))
	}
	event := rec.events[0]
	if event.Repo.String() != "forge.example.test/Herrscherd/herrscher" || event.Issue.Ref.Number() != 7 {
		t.Fatalf("event repo %q number %d", event.Repo.String(), event.Issue.Ref.Number())
	}
	if len(event.Issue.Labels) != 1 || event.Issue.Labels[0] != "ready" {
		t.Fatalf("labels = %v", event.Issue.Labels)
	}
	if len(event.Texts) != 1 || event.Texts[0] != "hello @alice" {
		t.Fatalf("texts = %q", event.Texts)
	}
}

func TestBadSignatureIsRefusedWithoutDispatch(t *testing.T) {
	wrongDigest := sign(t, "another-secret-value", []byte(announcedIssue))
	tests := map[string]string{
		"missing":         "",
		"wrong secret":    wrongDigest,
		"no sha256 tag":   strings.TrimPrefix(sign(t, testSecret, []byte(announcedIssue)), "sha256="),
		"not hexadecimal": "sha256=zz",
	}
	for name, signature := range tests {
		t.Run(name, func(t *testing.T) {
			rec := &recorder{}
			res := deliver(t, newTestHandler(t, rec.Dispatch), http.MethodPost, testEvent, []byte(announcedIssue), signature)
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
	res := deliver(t, newTestHandler(t, rec.Dispatch), http.MethodPost, testEvent, body, sign(t, testSecret, body))
	if res.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", res.Code)
	}
	if len(rec.events) != 0 {
		t.Fatalf("an oversized delivery dispatched %d events", len(rec.events))
	}
}

func TestDeliveryWithoutIDIsRefused(t *testing.T) {
	rec := &recorder{}
	res := deliverAs(t, newTestHandler(t, rec.Dispatch), http.MethodPost, testEvent, "", []byte(announcedIssue), sign(t, testSecret, []byte(announcedIssue)))
	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", res.Code)
	}
	if len(rec.events) != 0 {
		t.Fatal("a delivery without an id dispatched")
	}
}

func TestUnannouncedDeliveriesAreAcknowledgedWithoutDispatch(t *testing.T) {
	ignored := `{"repo":"https://forge.example.test/Herrscherd/herrscher","number":7,"stamp":"2026-11-01T09:00:00Z","ignored":true}`
	tests := map[string]struct{ event, body string }{
		"other event":   {"ping", announcedIssue},
		"no event":      {"", announcedIssue},
		"ignored shape": {testEvent, ignored},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			rec := &recorder{}
			res := signedDelivery(t, newTestHandler(t, rec.Dispatch), tc.event, tc.body)
			if res.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want 204", res.Code)
			}
			if len(rec.events) != 0 {
				t.Fatalf("dispatched %d events", len(rec.events))
			}
		})
	}
}

func TestUnparsableAnnouncementIsRefused(t *testing.T) {
	rec := &recorder{}
	res := signedDelivery(t, newTestHandler(t, rec.Dispatch), testEvent, `{"repo":`)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", res.Code)
	}
	if len(rec.events) != 0 {
		t.Fatal("an unparsable announcement dispatched")
	}
}

func TestStaleAnnouncementIsAcknowledgedWithoutEffect(t *testing.T) {
	rec := &recorder{}
	late := func() time.Time { return testNow().Add(time.Hour + time.Second) }
	res := signedDelivery(t, newTestHandlerAt(t, rec.Dispatch, late), testEvent, announcedIssue)
	if res.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", res.Code)
	}
	if len(rec.events) != 0 {
		t.Fatal("a stale announcement dispatched")
	}
}

func TestRepeatedDeliveryIsDispatchedOnce(t *testing.T) {
	rec := &recorder{}
	h := newTestHandler(t, rec.Dispatch)
	body := []byte(announcedIssue)
	signature := sign(t, testSecret, body)
	first := deliverAs(t, h, http.MethodPost, testEvent, "same-id", body, signature)
	second := deliverAs(t, h, http.MethodPost, testEvent, "same-id", body, signature)
	if first.Code != http.StatusAccepted || second.Code != http.StatusAccepted {
		t.Fatalf("statuses = %d, %d, want 202, 202", first.Code, second.Code)
	}
	if len(rec.events) != 1 {
		t.Fatalf("events = %d, want 1", len(rec.events))
	}
}

func TestFailedDispatchReleasesTheDeliveryForRetry(t *testing.T) {
	rec := &recorder{fail: errors.New("refused")}
	h := newTestHandler(t, rec.Dispatch)
	body := []byte(announcedIssue)
	signature := sign(t, testSecret, body)
	if res := deliverAs(t, h, http.MethodPost, testEvent, "retry-id", body, signature); res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", res.Code)
	}
	rec.fail = nil
	if res := deliverAs(t, h, http.MethodPost, testEvent, "retry-id", body, signature); res.Code != http.StatusAccepted {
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
	h := newTestHandler(t, dispatcher.Dispatch)
	body := []byte(announcedIssue)
	signature := sign(t, testSecret, body)
	var wg sync.WaitGroup
	for index := range maxInFlight {
		wg.Go(func() {
			deliverAs(t, h, http.MethodPost, testEvent, "busy-"+strconv.Itoa(index), body, signature)
		})
	}
	for range maxInFlight {
		<-dispatcher.entered
	}
	res := deliverAs(t, h, http.MethodPost, testEvent, "overflow", body, signature)
	close(dispatcher.release)
	wg.Wait()
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 beyond %d requests in flight", res.Code, maxInFlight)
	}
}

func TestOnlyPostOnTheRouteIsServed(t *testing.T) {
	res := deliver(t, newTestHandler(t, (&recorder{}).Dispatch), http.MethodGet, testEvent, nil, "")
	if res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", res.Code)
	}
}

func TestMalformedOrMissingSignatureNeverTakesAnInFlightSlot(t *testing.T) {
	dispatcher := &blockingDispatcher{entered: make(chan struct{}, maxInFlight), release: make(chan struct{})}
	h := newTestHandler(t, dispatcher.Dispatch)
	body := []byte(announcedIssue)
	signature := sign(t, testSecret, body)
	var wg sync.WaitGroup
	for index := range maxInFlight {
		wg.Go(func() {
			deliverAs(t, h, http.MethodPost, testEvent, "busy-"+strconv.Itoa(index), body, signature)
		})
	}
	for range maxInFlight {
		<-dispatcher.entered
	}
	defer wg.Wait()
	defer close(dispatcher.release)
	for _, header := range []string{"", "sha256=", "sha1=" + strings.Repeat("a", 64), "sha256=" + strings.Repeat("a", 63), "sha256=" + strings.Repeat("z", 64)} {
		res := deliverAs(t, h, http.MethodPost, testEvent, "unsigned", body, header)
		if res.Code != http.StatusUnauthorized {
			t.Fatalf("signature %q: status = %d, want 401 even with every slot busy", header, res.Code)
		}
	}
}

func TestUnavailableDispatchAnswers503AndReleasesTheDelivery(t *testing.T) {
	rec := &recorder{fail: errUnavailable}
	h := newTestHandler(t, rec.Dispatch)
	body := []byte(announcedIssue)
	signature := sign(t, testSecret, body)
	if res := deliverAs(t, h, http.MethodPost, testEvent, "closed-id", body, signature); res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", res.Code)
	}
	rec.fail = nil
	if res := deliverAs(t, h, http.MethodPost, testEvent, "closed-id", body, signature); res.Code != http.StatusAccepted {
		t.Fatalf("retry status = %d, want 202 once the delivery is released", res.Code)
	}
}

func TestUndeclaredWebhookIsRefused(t *testing.T) {
	cfg, err := ParseConfig("127.0.0.1:8787", testSecret)
	if err != nil {
		t.Fatal(err)
	}
	for name, webhook := range map[string]*contracts.IssueWebhook{
		"nil":       nil,
		"no route":  {EventHeader: eventHeader, DeliveryHeader: deliveryHeader, SignatureHeader: signatureHdr, SignaturePrefix: "sha256=", Parse: fakeParse},
		"no parser": {Route: testRoute, EventHeader: eventHeader, DeliveryHeader: deliveryHeader, SignatureHeader: signatureHdr, SignaturePrefix: "sha256="},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := newHandler(webhook, cfg, (&recorder{}).Dispatch, slog.New(slog.DiscardHandler), testNow)
			if !errors.Is(err, contracts.ErrInvalidIssueWebhook) {
				t.Fatalf("newHandler error = %v, want ErrInvalidIssueWebhook", err)
			}
		})
	}
}

func TestOnlyTheDeclaredRouteIsServed(t *testing.T) {
	res := httptest.NewRecorder()
	newTestHandler(t, (&recorder{}).Dispatch).ServeHTTP(res, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/webhooks/testforge", nil))
	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d on an undeclared route, want 404", res.Code)
	}
}
