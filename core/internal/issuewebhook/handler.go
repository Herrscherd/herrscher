package issuewebhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Path is the one URL a repository webhook posts its deliveries to.
const Path = "/webhooks/github"

const (
	signatureHeader = "X-Hub-Signature-256"
	eventHeader     = "X-Github-Event"
	deliveryHeader  = "X-Github-Delivery"
	signaturePrefix = "sha256="
	maxBodyBytes    = 1 << 20
	maxInFlight     = 8
	maxAge          = time.Hour
	maxDeliveries   = 4096
)

// ErrUnavailable is returned by a Dispatcher that no longer accepts events.
var ErrUnavailable = errors.New("issue webhook unavailable")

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
	secret    []byte
	dispatch  Dispatcher
	log       *slog.Logger
	now       func() time.Time
	inFlight  chan struct{}
	delivered *deliveryLog
}

// NewHandler returns the handler of Path that verifies deliveries against the secret of config.
func NewHandler(config Config, dispatch Dispatcher, log *slog.Logger, now func() time.Time) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST "+Path, &handler{
		secret:    config.secret,
		dispatch:  dispatch,
		log:       log,
		now:       now,
		inFlight:  make(chan struct{}, maxInFlight),
		delivered: newDeliveryLog(now, maxDeliveries, maxAge),
	})
	return mux
}

func (h *handler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	digest, wellFormed := signatureDigest(request.Header.Get(signatureHeader))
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
	deliveryID := request.Header.Get(deliveryHeader)
	if deliveryID == "" {
		response.WriteHeader(http.StatusBadRequest)
		return
	}
	switch request.Header.Get(eventHeader) {
	case "issues":
		h.handle(response, deliveryID, body, issueAnnouncement())
	case "issue_comment":
		h.handle(response, deliveryID, body, commentAnnouncement())
	default:
		response.WriteHeader(http.StatusNoContent)
	}
}

func signatureDigest(header string) ([]byte, bool) {
	digest, found := strings.CutPrefix(header, signaturePrefix)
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

func (h *handler) handle(response http.ResponseWriter, deliveryID string, body []byte, kind announcement) {
	var received delivery
	if err := json.Unmarshal(body, &received); err != nil {
		response.WriteHeader(http.StatusBadRequest)
		return
	}
	event, status := h.accept(deliveryID, received, kind)
	if status != 0 {
		response.WriteHeader(status)
		return
	}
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

func (h *handler) accept(deliveryID string, received delivery, kind announcement) (Event, int) {
	if !kind.opens(received.Action) || received.Issue.State != "open" || received.Issue.isPullRequest() || !kind.trusted(received) {
		return Event{}, http.StatusNoContent
	}
	if h.now().Sub(kind.stamp(received)) > maxAge {
		h.log.Debug("issue webhook: stale delivery ignored", "delivery", deliveryID)
		return Event{}, http.StatusAccepted
	}
	repo, err := contracts.ParseRepoRef(received.Repository.HTMLURL)
	if err != nil {
		return Event{}, http.StatusBadRequest
	}
	ref, err := contracts.NewIssueRef(repo, received.Issue.Number)
	if err != nil {
		return Event{}, http.StatusBadRequest
	}
	switch err := h.delivered.reserve(deliveryID); {
	case errors.Is(err, errDuplicateDelivery):
		h.log.Debug("issue webhook: repeated delivery ignored", "delivery", deliveryID)
		return Event{}, http.StatusAccepted
	case errors.Is(err, errDeliveryLogFull):
		return Event{}, http.StatusServiceUnavailable
	}
	return Event{Repo: repo, Issue: received.issue(ref), Texts: kind.texts(received)}, 0
}

type announcement struct {
	opens   func(action string) bool
	texts   func(delivery) []string
	stamp   func(delivery) time.Time
	trusted func(delivery) bool
}

func issueAnnouncement() announcement {
	return announcement{
		opens:   opensOnIssueAction,
		texts:   issueTexts,
		stamp:   func(received delivery) time.Time { return received.Issue.UpdatedAt },
		trusted: func(delivery) bool { return true },
	}
}

func commentAnnouncement() announcement {
	return announcement{
		opens: opensOnCommentAction,
		texts: commentTexts,
		stamp: func(received delivery) time.Time { return received.Comment.CreatedAt },
		trusted: func(received delivery) bool {
			return trustedAssociation(associationOf(received.Comment.AuthorAssociation))
		},
	}
}

func trustedAssociation(association contracts.AuthorAssociation) bool {
	return association == contracts.AssociationOwner ||
		association == contracts.AssociationMember ||
		association == contracts.AssociationCollaborator
}

func opensOnIssueAction(action string) bool {
	switch action {
	case "opened", "labeled", "edited", "reopened":
		return true
	}
	return false
}

func opensOnCommentAction(action string) bool {
	return action == "created"
}

func issueTexts(received delivery) []string {
	return []string{received.Issue.Body}
}

func commentTexts(received delivery) []string {
	return []string{received.Comment.Body, received.Issue.Body}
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

type delivery struct {
	Action     string      `json:"action"`
	Issue      wireIssue   `json:"issue"`
	Comment    wireComment `json:"comment"`
	Repository struct {
		HTMLURL string `json:"html_url"`
	} `json:"repository"`
}

type wireIssue struct {
	Number            int             `json:"number"`
	Title             string          `json:"title"`
	Body              string          `json:"body"`
	HTMLURL           string          `json:"html_url"`
	State             string          `json:"state"`
	User              wireUser        `json:"user"`
	AuthorAssociation string          `json:"author_association"`
	Labels            []wireLabel     `json:"labels"`
	PullRequest       json.RawMessage `json:"pull_request"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type wireUser struct {
	Login string `json:"login"`
	ID    int64  `json:"id"`
	Type  string `json:"type"`
}

type wireLabel struct {
	Name string `json:"name"`
}

type wireComment struct {
	Body              string    `json:"body"`
	AuthorAssociation string    `json:"author_association"`
	CreatedAt         time.Time `json:"created_at"`
}

func (i wireIssue) isPullRequest() bool {
	return len(i.PullRequest) > 0 && string(i.PullRequest) != "null"
}

func (d delivery) issue(ref contracts.IssueRef) contracts.Issue {
	labels := make([]string, 0, len(d.Issue.Labels))
	for _, label := range d.Issue.Labels {
		labels = append(labels, label.Name)
	}
	return contracts.Issue{
		Ref:       ref,
		Title:     d.Issue.Title,
		Body:      d.Issue.Body,
		URL:       d.Issue.HTMLURL,
		Author:    contracts.ForgeActor{Login: d.Issue.User.Login, ID: d.Issue.User.ID, Association: associationOf(d.Issue.AuthorAssociation), Bot: d.Issue.User.Type == "Bot"},
		Labels:    labels,
		CreatedAt: d.Issue.CreatedAt,
		UpdatedAt: d.Issue.UpdatedAt,
	}
}

func associationOf(text string) contracts.AuthorAssociation {
	switch text {
	case "":
		return contracts.AssociationNone
	case "OWNER":
		return contracts.AssociationOwner
	case "MEMBER":
		return contracts.AssociationMember
	case "COLLABORATOR":
		return contracts.AssociationCollaborator
	case "CONTRIBUTOR":
		return contracts.AssociationContributor
	case "FIRST_TIMER", "FIRST_TIME_CONTRIBUTOR":
		return contracts.AssociationFirstTimer
	case "NONE":
		return contracts.AssociationNone
	}
	return contracts.AssociationOther
}
