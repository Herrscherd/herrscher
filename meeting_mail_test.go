package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/operatorterminal"
)

const (
	meetingTitle    = "Point budget"
	meetingOperator = "op@example.test"
	meetingGuest    = "ana@example.test"
	meetingAbsentee = "luc@example.test"
	meetingWait     = 30 * time.Second
	meetingRounds   = 3
	meetingRefresh  = 11 * time.Minute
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
	routes    *http.ServeMux
	mails     []fakeMail
	start     time.Time
	cancelled bool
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
	if p.cancelled {
		answerJSON(out, map[string]any{"items": []any{}})
		return
	}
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

func signedIn(tb testing.TB, statePath, family string, provider *fakeProvider, instance connectors.Instance) connectors.Service {
	tb.Helper()
	connector, held := terminalConnector(family)
	if !held {
		tb.Fatalf("this binary holds no %s connector", family)
	}
	service := operatorterminal.ConnectorService(statePath, connector).WithOAuthClient(&http.Client{Transport: provider})
	answered := make(chan error, 1)
	link := func(link string) { go func() { answered <- answerSignIn(tb.Context(), link) }() }
	if err := service.ConnectOAuth(tb.Context(), instance, link, connectors.OAuthPages{}, nil); err != nil {
		tb.Fatalf("sign %s in: %v", instance.Name, err)
	}
	if err := <-answered; err != nil {
		tb.Fatalf("answer the sign in of %s: %v", instance.Name, err)
	}
	return service
}

func throughProvider(tb testing.TB, provider *fakeProvider) {
	tb.Helper()
	previous := http.DefaultTransport
	http.DefaultTransport = provider
	tb.Cleanup(func() { http.DefaultTransport = previous })
}

func TestAMeetingIsAnnouncedWithTheMailsOfTheRealMailConnector(t *testing.T) {
	isolateConnectState(t)
	start := time.Now().Add(10 * time.Minute).Truncate(time.Second)
	provider := newFakeProvider(
		start,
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
	var announced []string
	calendar.WithPeerFamilies([]*contracts.Connector{mailbox.Connector()}).RunNotifies(ctx,
		func(_ string, notice contracts.OperatorNotice) bool {
			announced = append(announced, fmt.Sprintf("%s %v %v", notice.Key, notice.Params["Title"], notice.Params["Mails"]))
			stop()
			return true
		},
		func(instance string, err error) {
			t.Errorf("notify %s: %v", instance, err)
			stop()
		})
	if want := []string{"calendar.notice.meeting_prep " + meetingTitle + " 1"}; !slices.Equal(announced, want) {
		t.Fatalf("announced = %q, want %q", announced, want)
	}
}

type meetingHost struct {
	posted []string
	warned []error
}

func (h *meetingHost) run(tb testing.TB, service connectors.Service, rounds int, onPost func()) {
	tb.Helper()
	ctx, stop := context.WithCancel(tb.Context())
	go service.RunNotifies(ctx,
		func(_ string, notice contracts.OperatorNotice) bool {
			h.posted = append(h.posted, fmt.Sprintf("%s withdraw=%t", notice.ID, notice.Withdraw))
			onPost()
			return true
		},
		func(_ string, err error) { h.warned = append(h.warned, err) })
	time.Sleep(time.Duration(rounds)*service.Connector().NotifyEvery() - time.Second)
	stop()
	synctest.Wait()
}

func TestAMeetingCancelledAcrossARestartIsWithdrawnOnceItsRefusedAcknowledgementIsRepeated(t *testing.T) {
	isolateConnectState(t)
	statePath := filepath.Join(t.TempDir(), "state.json")
	provider := newFakeProvider(time.Time{})
	neverCached := "work-" + strings.ToLower(rand.Text()[:8])
	service := signedIn(t, statePath, "calendar", provider, connectors.Instance{Name: neverCached, Kind: "google", Settings: map[string]string{"client_id": "client"}})
	throughProvider(t, provider)
	instanceDir := filepath.Join(connectors.DirOf(filepath.Dir(statePath), "calendar"), neverCached)
	if err := os.MkdirAll(instanceDir, 0o700); err != nil {
		t.Fatal(err)
	}
	ledger := filepath.Join(instanceDir, "prep.json")

	synctest.Test(t, func(t *testing.T) {
		provider.start = time.Now().Add(25 * time.Minute)
		meeting := "prep:primary|budget|" + provider.start.UTC().Format(time.RFC3339)
		var recorded []byte
		var before meetingHost
		before.run(t, service, 1, func() {
			var err error
			if recorded, err = os.ReadFile(ledger); err != nil {
				t.Errorf("read the ledger of the connector: %v", err)
			}
			if err := os.WriteFile(ledger, []byte("{"), 0o600); err != nil {
				t.Errorf("break the ledger of the connector: %v", err)
			}
		})
		if want := []string{meeting + " withdraw=false"}; !slices.Equal(before.posted, want) || len(before.warned) != 1 {
			t.Fatalf("before the restart, posted %q and warned %v, want %q and one refused acknowledgement", before.posted, before.warned, want)
		}

		if err := os.WriteFile(ledger, recorded, 0o600); err != nil {
			t.Fatal(err)
		}
		provider.cancelled = true
		time.Sleep(meetingRefresh)

		var after meetingHost
		after.run(t, operatorterminal.ConnectorService(statePath, service.Connector()), meetingRounds, func() {})
		if want := []string{meeting + " withdraw=true"}; !slices.Equal(after.posted, want) || len(after.warned) != 0 {
			t.Fatalf("after the restart, posted %q and warned %v, want %q and no warning", after.posted, after.warned, want)
		}
	})
}
