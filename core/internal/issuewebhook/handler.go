package issuewebhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Path is the one URL a repository webhook posts its deliveries to.
const Path = "/webhooks/github"

const (
	signatureHeader = "X-Hub-Signature-256"
	eventHeader     = "X-Github-Event"
	signaturePrefix = "sha256="
	maxBodyBytes    = 1 << 20
)

// Event is an issue that a verified delivery announces: its repository, the issue, and the texts a mention of a login may sit in.
type Event struct {
	Repo  contracts.ForgeRepoRef
	Issue contracts.Issue
	Texts []string
}

// Dispatcher receives the events of verified deliveries. It returns an error only when an event could not be handled.
type Dispatcher interface {
	Dispatch(ctx context.Context, event Event) error
}

type handler struct {
	secret   []byte
	dispatch Dispatcher
	log      *slog.Logger
}

// NewHandler returns the handler of Path. It refuses a delivery whose signature does not match the secret of config, and passes the issue events of the others to dispatch.
func NewHandler(config Config, dispatch Dispatcher, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST "+Path, &handler{secret: config.secret, dispatch: dispatch, log: log})
	return mux
}

func (h *handler) ServeHTTP(response http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(response, r.Body, maxBodyBytes))
	if err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			response.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		response.WriteHeader(http.StatusBadRequest)
		return
	}
	if !h.signed(r.Header.Get(signatureHeader), body) {
		response.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.Header.Get(eventHeader) {
	case "issues":
		h.handle(response, r, body, opensOnIssueAction, issueTexts)
	case "issue_comment":
		h.handle(response, r, body, opensOnCommentAction, commentTexts)
	default:
		response.WriteHeader(http.StatusNoContent)
	}
}

func (h *handler) signed(header string, body []byte) bool {
	digest, found := strings.CutPrefix(header, signaturePrefix)
	if !found {
		return false
	}
	got, err := hex.DecodeString(digest)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, h.secret)
	if _, err := mac.Write(body); err != nil {
		return false
	}
	return hmac.Equal(got, mac.Sum(nil))
}

func (h *handler) handle(response http.ResponseWriter, r *http.Request, body []byte, opens func(string) bool, texts func(delivery) []string) {
	var received delivery
	if err := json.Unmarshal(body, &received); err != nil {
		response.WriteHeader(http.StatusBadRequest)
		return
	}
	if !opens(received.Action) || received.Issue.State != "open" || received.Issue.isPullRequest() {
		response.WriteHeader(http.StatusNoContent)
		return
	}
	repo, err := contracts.ParseRepoRef(received.Repository.HTMLURL)
	if err != nil {
		response.WriteHeader(http.StatusBadRequest)
		return
	}
	ref, err := contracts.NewIssueRef(repo, received.Issue.Number)
	if err != nil {
		response.WriteHeader(http.StatusBadRequest)
		return
	}
	event := Event{Repo: repo, Issue: received.issue(ref), Texts: texts(received)}
	if err := h.dispatch.Dispatch(r.Context(), event); err != nil {
		h.log.Warn("issue webhook: dispatch failed", "repo", repo.String(), "number", ref.Number(), "err", err)
		response.WriteHeader(http.StatusInternalServerError)
		return
	}
	response.WriteHeader(http.StatusAccepted)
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
	Body string `json:"body"`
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
