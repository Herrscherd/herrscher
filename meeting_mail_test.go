package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/host"
)

const (
	meetingTitle    = "Point budget"
	meetingOperator = "op@example.test"
	meetingGuest    = "ana@example.test"
	meetingAbsentee = "luc@example.test"
	meetingWait     = 30 * time.Second
)

type fakeMail struct {
	id      string
	subject string
	from    string
	to      string
	date    time.Time
}

func (m fakeMail) matches(term string) bool {
	operator, value, _ := strings.Cut(term, ":")
	switch operator {
	case "from":
		return m.from == value
	case "to":
		return m.to == value
	case "subject":
		return strings.Contains(strings.ToLower(m.subject), strings.Trim(value, `"`))
	case "after", "before":
		bound, err := strconv.ParseInt(value, 10, 64)
		return err == nil && (operator == "after") == (m.date.Unix() > bound)
	default:
		return false
	}
}

func (m fakeMail) found(criteria string) bool {
	anyOf := regexp.MustCompile(`\{([^}]*)\}`)
	term := regexp.MustCompile(`\w+:("[^"]*"|\S+)`)
	for _, group := range anyOf.FindAllStringSubmatch(criteria, -1) {
		if !slices.ContainsFunc(term.FindAllString(group[1], -1), m.matches) {
			return false
		}
	}
	for _, required := range term.FindAllString(anyOf.ReplaceAllString(criteria, ""), -1) {
		if !m.matches(required) {
			return false
		}
	}
	return true
}

type fakeProvider struct {
	routes *http.ServeMux
	mails  []fakeMail
	start  time.Time
}

func newFakeProvider(start time.Time, mails ...fakeMail) *fakeProvider {
	provider := &fakeProvider{routes: http.NewServeMux(), mails: mails, start: start}
	provider.routes.HandleFunc("POST oauth2.googleapis.com/token", provider.grant)
	provider.routes.HandleFunc("GET www.googleapis.com/calendar/v3/calendars/primary/events", provider.events)
	provider.routes.HandleFunc("GET gmail.googleapis.com/gmail/v1/users/me/messages", provider.search)
	provider.routes.HandleFunc("GET gmail.googleapis.com/gmail/v1/users/me/messages/{id}", provider.message)
	return provider
}

func (p *fakeProvider) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.Host = request.URL.Host
	recorder := httptest.NewRecorder()
	p.routes.ServeHTTP(recorder, request)
	return recorder.Result(), nil
}

func answerJSON(out http.ResponseWriter, body any) {
	out.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(out).Encode(body); err != nil {
		http.Error(out, err.Error(), http.StatusInternalServerError)
	}
}

func (p *fakeProvider) grant(out http.ResponseWriter, _ *http.Request) {
	answerJSON(out, map[string]any{"access_token": "access", "refresh_token": "refresh", "token_type": "Bearer", "expires_in": 3600})
}

func (p *fakeProvider) events(out http.ResponseWriter, _ *http.Request) {
	answerJSON(out, map[string]any{"items": []any{map[string]any{
		"id": "budget", "status": "confirmed", "summary": meetingTitle,
		"start": map[string]string{"dateTime": p.start.Format(time.RFC3339)},
		"end":   map[string]string{"dateTime": p.start.Add(time.Hour).Format(time.RFC3339)},
		"attendees": []any{
			map[string]any{"email": meetingOperator, "self": true},
			map[string]any{"email": meetingGuest},
			map[string]any{"email": meetingAbsentee},
		},
	}}})
}

func (p *fakeProvider) search(out http.ResponseWriter, request *http.Request) {
	messages := []map[string]string{}
	for _, mail := range p.mails {
		if mail.found(request.URL.Query().Get("q")) {
			messages = append(messages, map[string]string{"id": mail.id})
		}
	}
	answerJSON(out, map[string]any{"messages": messages})
}

func (p *fakeProvider) message(out http.ResponseWriter, request *http.Request) {
	index := slices.IndexFunc(p.mails, func(mail fakeMail) bool { return mail.id == request.PathValue("id") })
	if index < 0 {
		http.NotFound(out, request)
		return
	}
	mail := p.mails[index]
	answerJSON(out, map[string]any{
		"id":           mail.id,
		"internalDate": strconv.FormatInt(mail.date.UnixMilli(), 10),
		"payload": map[string]any{"headers": []map[string]string{
			{"name": "Subject", "value": mail.subject},
			{"name": "From", "value": mail.from},
			{"name": "To", "value": mail.to},
		}},
	})
}

func answerSignIn(ctx context.Context, link string) error {
	authorize, err := url.Parse(link)
	if err != nil {
		return err
	}
	asked := authorize.Query()
	callback := asked.Get("redirect_uri") + "?" + url.Values{"code": {"code"}, "state": {asked.Get("state")}}.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, callback, http.NoBody)
	if err != nil {
		return err
	}
	browser := &http.Client{Transport: &http.Transport{}}
	defer browser.CloseIdleConnections()
	response, err := browser.Do(request)
	if err != nil {
		return err
	}
	return response.Body.Close()
}

func signedIn(t *testing.T, statePath, family string, provider *fakeProvider, instance connectors.Instance) connectors.Service {
	t.Helper()
	connector, held := terminalConnector(family)
	if !held {
		t.Fatalf("this binary holds no %s connector", family)
	}
	service := host.ConnectorTerminalService(statePath, connector).WithOAuthClient(&http.Client{Transport: provider})
	answered := make(chan error, 1)
	link := func(link string) { go func() { answered <- answerSignIn(t.Context(), link) }() }
	if err := service.ConnectOAuth(t.Context(), instance, link, connectors.OAuthPages{}, nil); err != nil {
		t.Fatalf("sign %s in: %v", instance.Name, err)
	}
	if err := <-answered; err != nil {
		t.Fatalf("answer the sign in of %s: %v", instance.Name, err)
	}
	return service
}

func throughProvider(t *testing.T, provider *fakeProvider) {
	t.Helper()
	previous := http.DefaultTransport
	http.DefaultTransport = provider
	t.Cleanup(func() { http.DefaultTransport = previous })
}

func TestAMeetingIsAnnouncedWithTheMailsOfTheRealMailConnector(t *testing.T) {
	isolateConnectState(t)
	start := time.Now().Add(10 * time.Minute).Truncate(time.Second)
	provider := newFakeProvider(start,
		fakeMail{id: "between-two-attendees", subject: "Re: " + meetingTitle, from: meetingGuest, to: meetingOperator, date: start.Add(-time.Hour)},
		fakeMail{id: "to-a-stranger", subject: meetingTitle, from: meetingGuest, to: "stranger@example.test", date: start.Add(-time.Hour)},
		fakeMail{id: "too-old", subject: meetingTitle, from: meetingGuest, to: meetingOperator, date: start.AddDate(0, 0, -30)},
	)
	statePath := filepath.Join(t.TempDir(), "state.json")
	mailbox := signedIn(t, statePath, "mail", provider, connectors.Instance{Name: "work-mail", Kind: "gmail", Settings: map[string]string{"client_id": "client"}})
	calendar := signedIn(t, statePath, "calendar", provider, connectors.Instance{Name: "work", Kind: "google", Settings: map[string]string{"client_id": "client", "mail_instances": "work-mail"}})
	throughProvider(t, provider)

	ctx, stop := context.WithTimeout(t.Context(), meetingWait)
	defer stop()
	announced := make(chan string, 1)
	calendar.WithPeerFamilies([]*contracts.Connector{mailbox.Connector()}).RunNotifies(ctx,
		func(_ string, notice contracts.OperatorNotice) bool {
			announced <- fmt.Sprintf("%s %v %v", notice.Key, notice.Params["Title"], notice.Params["Mails"])
			stop()
			return true
		},
		func(instance string, err error) {
			t.Errorf("notify %s: %v", instance, err)
			stop()
		})
	select {
	case got := <-announced:
		if want := "calendar.notice.meeting_prep " + meetingTitle + " 1"; got != want {
			t.Fatalf("notice = %q, want %q", got, want)
		}
	default:
		t.Fatal("the meeting was not announced")
	}
}
