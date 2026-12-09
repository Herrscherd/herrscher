package issuewebhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	maxBodyBytes  = 1 << 20
	maxInFlight   = 8
	maxAge        = time.Hour
	maxDeliveries = 4096
)

// ErrUnavailable is returned by a Dispatcher that no longer accepts events.
var ErrUnavailable = errors.New("issue webhook unavailable")

// ErrReservedRoute reports a webhook route the host already serves itself.
var ErrReservedRoute = errors.New("issue webhook route is reserved by the host")

var hostRoutes = []string{"/health"}

var (
	errDuplicateDelivery = errors.New("delivery already handled")
	errDeliveryLogFull   = errors.New("too many deliveries in the last hour")
)

// Event is an issue announced by a verified delivery, with the texts a mention may sit in.
type Event struct {
	Repo  contracts.ForgeRepoRef
	Issue contracts.Issue
	Texts []string
}

// Dispatcher receives the events of verified deliveries.
type Dispatcher interface {
	Dispatch(event Event) error
}

type handler struct {
	webhook   *contracts.IssueWebhook
	secret    []byte
	dispatch  Dispatcher
	log       *slog.Logger
	now       func() time.Time
	inFlight  chan struct{}
	delivered *deliveryLog
}

// NewHandler returns the handler of the route webhook declares, refused when webhook is invalid or takes a host route.
func NewHandler(webhook *contracts.IssueWebhook, config Config, dispatch Dispatcher, log *slog.Logger, now func() time.Time) (http.Handler, error) {
	if err := webhook.Validate(); err != nil {
		return nil, err
	}
	if slices.Contains(hostRoutes, webhook.Route) {
		return nil, fmt.Errorf("%w: route %q", ErrReservedRoute, webhook.Route)
	}
	mux := http.NewServeMux()
	mux.Handle("POST "+webhook.Route, &handler{
		webhook:   webhook,
		secret:    config.secret,
		dispatch:  dispatch,
		log:       log,
		now:       now,
		inFlight:  make(chan struct{}, maxInFlight),
		delivered: newDeliveryLog(now, maxDeliveries, maxAge),
	})
	return mux, nil
}

func (h *handler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	digest, wellFormed := h.signatureDigest(request.Header.Get(h.webhook.SignatureHeader))
	if !wellFormed {
		response.WriteHeader(http.StatusUnauthorized)
		return
	}
	select {
	case h.inFlight <- struct{}{}:
		defer func() { <-h.inFlight }()
	default:
		response.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(response, request.Body, maxBodyBytes))
	if err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			response.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		response.WriteHeader(http.StatusBadRequest)
		return
	}
	if !h.authentic(digest, body) {
		response.WriteHeader(http.StatusUnauthorized)
		return
	}
	deliveryID := request.Header.Get(h.webhook.DeliveryHeader)
	if deliveryID == "" {
		response.WriteHeader(http.StatusBadRequest)
		return
	}
	h.handle(response, deliveryID, request.Header.Get(h.webhook.EventHeader), body)
}

func (h *handler) signatureDigest(header string) ([]byte, bool) {
	digest, found := strings.CutPrefix(header, h.webhook.SignaturePrefix)
	if !found || len(digest) != hex.EncodedLen(sha256.Size) {
		return nil, false
	}
	got, err := hex.DecodeString(digest)
	return got, err == nil
}

func (h *handler) authentic(digest, body []byte) bool {
	mac := hmac.New(sha256.New, h.secret)
	if _, err := mac.Write(body); err != nil {
		return false
	}
	return hmac.Equal(digest, mac.Sum(nil))
}

func (h *handler) handle(response http.ResponseWriter, deliveryID, name string, body []byte) {
	announcement, announces, err := h.webhook.Parse(name, body)
	if err != nil {
		response.WriteHeader(http.StatusBadRequest)
		return
	}
	if !announces {
		response.WriteHeader(http.StatusNoContent)
		return
	}
	if h.now().Sub(announcement.Stamp) > maxAge {
		h.log.Debug("issue webhook: stale delivery ignored", "delivery", deliveryID)
		response.WriteHeader(http.StatusAccepted)
		return
	}
	switch err := h.delivered.reserve(deliveryID); {
	case errors.Is(err, errDuplicateDelivery):
		h.log.Debug("issue webhook: repeated delivery ignored", "delivery", deliveryID)
		response.WriteHeader(http.StatusAccepted)
		return
	case errors.Is(err, errDeliveryLogFull):
		response.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	event := Event{Repo: announcement.Repo, Issue: announcement.Issue, Texts: announcement.Texts}
	if err := h.dispatch.Dispatch(event); err != nil {
		h.delivered.release(deliveryID)
		if errors.Is(err, ErrUnavailable) {
			response.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		h.log.Warn("issue webhook: dispatch failed", "repo", event.Repo.String(), "number", event.Issue.Ref.Number(), "err", err)
		response.WriteHeader(http.StatusInternalServerError)
		return
	}
	response.WriteHeader(http.StatusAccepted)
}

type deliveryLog struct {
	mu   sync.Mutex
	now  func() time.Time
	ttl  time.Duration
	max  int
	seen map[string]time.Time
}

func newDeliveryLog(now func() time.Time, limit int, ttl time.Duration) *deliveryLog {
	return &deliveryLog{now: now, ttl: ttl, max: limit, seen: make(map[string]time.Time)}
}

func (l *deliveryLog) reserve(deliveryID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	current := l.now()
	for seenID, at := range l.seen {
		if current.Sub(at) >= l.ttl {
			delete(l.seen, seenID)
		}
	}
	if _, repeated := l.seen[deliveryID]; repeated {
		return errDuplicateDelivery
	}
	if len(l.seen) >= l.max {
		return errDeliveryLogFull
	}
	l.seen[deliveryID] = current
	return nil
}

func (l *deliveryLog) release(deliveryID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.seen, deliveryID)
}
