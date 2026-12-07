package oauthflow

import (
	"context"
	"errors"
	"html"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const testWait = 5 * time.Second

func listenedAt(t *testing.T, link string) string {
	t.Helper()
	authURL, err := url.Parse(link)
	if err != nil {
		t.Fatalf("authorization URL: %v", err)
	}
	return authURL.Query().Get("redirect_uri")
}

func assertNotListening(t *testing.T, redirect string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	addr := strings.TrimPrefix(strings.TrimSuffix(redirect, callbackPath), "http://")
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err == nil {
		if closeErr := conn.Close(); closeErr != nil {
			t.Errorf("the probe connection could not be closed: %v", closeErr)
		}
		t.Fatalf("the loopback %s still listens after the sign in ended", addr)
	}
}

func TestAuthorizeExchangesTheCodeWithPKCE(t *testing.T) {
	provider := newFakeProvider(t)
	var redirect string
	tokens, err := Authorize(context.Background(), Request{
		Client:   loopbackClient(),
		Wait:     testWait,
		Endpoint: provider.endpoint(),
		Link: func(link string) {
			redirect = listenedAt(t, link)
			provider.browser(link, url.Values{"code": {goodCode}})
		},
	})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if tokens.AccessToken != "AT-1" || tokens.RefreshToken != goodRefresh || tokens.Expiry.IsZero() {
		t.Fatalf("tokens = %v, want the access token of the first exchange, the refresh token and an expiry", tokens)
	}
	assertNotListening(t, redirect)
}

func TestAuthorizeWaitsForTheRightStateAfterAForeignCallback(t *testing.T) {
	provider := newFakeProvider(t)
	var redirect string
	tokens, err := Authorize(context.Background(), Request{
		Client:   loopbackClient(),
		Endpoint: provider.endpoint(),
		Wait:     5 * time.Second,
		Link: func(link string) {
			redirect = listenedAt(t, link)
			provider.answerAt(link, redirect, url.Values{"error": {"access_denied"}, "state": {"WRONG"}})
			provider.browser(link, url.Values{"code": {goodCode}})
		},
	})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if tokens.AccessToken != "AT-1" {
		t.Fatalf("access token = %q, want the one of the sign in", tokens.AccessToken)
	}
	if exchanges, _ := provider.counts(); exchanges != 1 {
		t.Fatalf("%d exchanges, want one: the foreign callback is never exchanged", exchanges)
	}
	assertNotListening(t, redirect)
}

func TestAuthorizeNeverOffersACallbackWithoutAState(t *testing.T) {
	for name, query := range map[string]url.Values{
		"without a state":     {"code": {goodCode}},
		"with an empty state": {"code": {goodCode}, "state": {""}},
	} {
		t.Run(name, func(t *testing.T) {
			provider := newFakeProvider(t)
			var redirect string
			_, err := Authorize(context.Background(), Request{
				Client:   loopbackClient(),
				Endpoint: provider.endpoint(),
				Wait:     300 * time.Millisecond,
				Link: func(link string) {
					redirect = listenedAt(t, link)
					provider.answerAt(link, redirect, query)
				},
			})
			if !errors.Is(err, ErrFlowLate) {
				t.Fatalf("Authorize error = %v, want ErrFlowLate: a callback without the state is not an answer", err)
			}
			if exchanges, _ := provider.counts(); exchanges != 0 {
				t.Fatalf("%d exchanges for a callback without the state, want none", exchanges)
			}
			assertNotListening(t, redirect)
		})
	}
}

func TestAuthorizeReportsTheProviderRefusal(t *testing.T) {
	provider := newFakeProvider(t)
	_, err := Authorize(context.Background(), Request{
		Client:   loopbackClient(),
		Wait:     testWait,
		Endpoint: provider.endpoint(),
		Link: func(link string) {
			provider.browser(link, url.Values{"error": {"access_denied"}})
		},
	})
	if !errors.Is(err, ErrProviderRefused) {
		t.Fatalf("Authorize error = %v, want ErrProviderRefused", err)
	}
}

func TestAuthorizeRefusesAnExchangeWithAWrongVerifier(t *testing.T) {
	provider := newFakeProvider(t)
	_, err := Authorize(context.Background(), Request{
		Client:   loopbackClient(),
		Wait:     testWait,
		Endpoint: provider.endpoint(),
		Link: func(link string) {
			provider.forged = "not-the-challenge-of-this-sign-in"
			provider.browser(link, url.Values{"code": {goodCode}})
		},
	})
	if !errors.Is(err, ErrProviderRefused) {
		t.Fatalf("Authorize error = %v, want ErrProviderRefused", err)
	}
}

func TestAuthorizeTimesOutAndClosesTheListener(t *testing.T) {
	provider := newFakeProvider(t)
	var redirect string
	_, err := Authorize(context.Background(), Request{
		Client:   loopbackClient(),
		Endpoint: provider.endpoint(),
		Wait:     50 * time.Millisecond,
		Link: func(link string) {
			redirect = listenedAt(t, link)
		},
	})
	if !errors.Is(err, ErrFlowLate) {
		t.Fatalf("Authorize error = %v, want ErrFlowLate", err)
	}
	assertNotListening(t, redirect)
}

func TestAuthorizeStopsOnCancelAndClosesTheListener(t *testing.T) {
	provider := newFakeProvider(t)
	ctx, cancel := context.WithCancel(context.Background())
	var redirect string
	_, err := Authorize(ctx, Request{
		Client:   loopbackClient(),
		Endpoint: provider.endpoint(),
		Link: func(link string) {
			redirect = listenedAt(t, link)
			cancel()
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Authorize error = %v, want context.Canceled", err)
	}
	assertNotListening(t, redirect)
}

func TestAuthorizeNeedsALinkToShow(t *testing.T) {
	_, err := Authorize(context.Background(), Request{Client: loopbackClient(), Endpoint: newFakeProvider(t).endpoint()})
	if !errors.Is(err, ErrNoLink) {
		t.Fatalf("Authorize error = %v, want ErrNoLink", err)
	}
}

func TestAuthorizeNeverPrintsTheTokens(t *testing.T) {
	provider := newFakeProvider(t)
	tokens, err := Authorize(context.Background(), Request{
		Client:   loopbackClient(),
		Wait:     testWait,
		Endpoint: provider.endpoint(),
		Link: func(link string) {
			provider.browser(link, url.Values{"code": {goodCode}})
		},
	})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if strings.Contains(tokens.String(), tokens.AccessToken) || strings.Contains(tokens.String(), tokens.RefreshToken) {
		t.Fatalf("Tokens prints a token: %s", tokens.String())
	}
}

func TestAuthorizeAcceptsTheLoopbackByItsName(t *testing.T) {
	provider := newFakeProvider(t)
	var redirect string
	tokens, err := Authorize(context.Background(), Request{
		Client:   loopbackClient(),
		Wait:     testWait,
		Endpoint: provider.endpoint(),
		Link: func(link string) {
			redirect = listenedAt(t, link)
			byName := strings.Replace(redirect, loopbackIP, loopbackName, 1)
			provider.answerAt(link, byName, url.Values{"code": {goodCode}, "state": {stateOf(t, link)}})
		},
	})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if tokens.AccessToken != "AT-1" {
		t.Fatalf("tokens = %v, want the access token of the first exchange", tokens)
	}
	assertNotListening(t, redirect)
}

func TestAuthorizeRefusesACallbackThatIsNotTheLoopback(t *testing.T) {
	provider := newFakeProvider(t)
	var redirect string
	tokens, err := Authorize(context.Background(), Request{
		Client:   loopbackClient(),
		Wait:     testWait,
		Endpoint: provider.endpoint(),
		Link: func(link string) {
			redirect = listenedAt(t, link)
			state := stateOf(t, link)
			foreign := mustRequest(t, redirect+"?"+url.Values{"code": {goodCode}, "state": {state}}.Encode())
			foreign.Host = "rebind.example:" + portOf(t, redirect)
			if status := statusOf(t, foreign); status != http.StatusNotFound {
				t.Errorf("a callback named %q answered %d, want 404", foreign.Host, status)
			}
			provider.answerAt(link, redirect, url.Values{"code": {goodCode}, "state": {state}})
		},
	})
	if err != nil {
		t.Fatalf("Authorize after a refused foreign callback: %v", err)
	}
	if tokens.AccessToken != "AT-1" {
		t.Fatalf("tokens = %v, want the access token of the first exchange", tokens)
	}
}

func TestAGateAdmitsOneSignInAtATime(t *testing.T) {
	provider := newFakeProvider(t)
	gate := new(Gate)
	var redirect string
	_, err := Authorize(context.Background(), Request{
		Client:   loopbackClient(),
		Wait:     testWait,
		Endpoint: provider.endpoint(),
		Gate:     gate,
		Link: func(link string) {
			redirect = listenedAt(t, link)
			_, second := Authorize(context.Background(), Request{
				Client:   loopbackClient(),
				Wait:     testWait,
				Endpoint: provider.endpoint(),
				Gate:     gate,
				Link: func(string) {
					t.Error("a second sign in of the family showed its link while the first one waited")
				},
			})
			if !errors.Is(second, ErrFlowBusy) {
				t.Errorf("second sign in = %v, want ErrFlowBusy", second)
			}
			provider.answerAt(link, redirect, url.Values{"code": {goodCode}, "state": {stateOf(t, link)}})
		},
	})
	if err != nil {
		t.Fatalf("first sign in: %v", err)
	}
	release, err := gate.Enter()
	if err != nil {
		t.Fatalf("the gate is still held after the first sign in ended: %v", err)
	}
	release()
}

func stateOf(t *testing.T, link string) string {
	t.Helper()
	authURL, err := url.Parse(link)
	if err != nil {
		t.Fatalf("authorization URL: %v", err)
	}
	return authURL.Query().Get("state")
}

func portOf(t *testing.T, redirect string) string {
	t.Helper()
	parsed, err := url.Parse(redirect)
	if err != nil {
		t.Fatalf("redirect: %v", err)
	}
	return parsed.Port()
}

func mustRequest(t *testing.T, target string) *http.Request {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target, http.NoBody)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	return request
}

func statusOf(t *testing.T, request *http.Request) int {
	t.Helper()
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("request %s: %v", request.URL, err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	return response.StatusCode
}

func TestTheAuthorizationLinkCarriesNoSecretAndNoVerifier(t *testing.T) {
	endpoint := contracts.OAuthEndpoint{AuthURL: "https://id.example/authorize", TokenURL: "https://id.example/token", ClientID: "client-test", PublicClientSecret: "client-secret-value", Scopes: []string{"a", "b"}}
	link, err := authorizeURL(endpoint, "http://127.0.0.1:4000/callback", "state-value", "challenge-value", "")
	if err != nil {
		t.Fatalf("authorizeURL: %v", err)
	}
	query, err := url.Parse(link)
	if err != nil {
		t.Fatalf("link: %v", err)
	}
	keys := slices.Sorted(maps.Keys(query.Query()))
	want := []string{"access_type", "client_id", "code_challenge", "code_challenge_method", "redirect_uri", "response_type", "scope", "state"}
	if !slices.Equal(keys, want) {
		t.Fatalf("link query keys = %q, want %q", keys, want)
	}
	if strings.Contains(link, "client-secret-value") || strings.Contains(link, "code_verifier") {
		t.Fatalf("the link carries a secret or the verifier: %s", link)
	}
}

func statusFromBrowser(target string) int {
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target, http.NoBody)
	if err != nil {
		return -1
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return -1
	}
	status := response.StatusCode
	if err := response.Body.Close(); err != nil {
		return -1
	}
	return status
}

func TestAuthorizeAnswersTheBrowserBeforeItsListenerCloses(t *testing.T) {
	for range 300 {
		provider := newFakeProvider(t)
		statuses := make(chan int, 1)
		_, err := Authorize(context.Background(), Request{
			Client:   loopbackClient(),
			Endpoint: provider.endpoint(),
			Wait:     testWait,
			Link: func(link string) {
				authURL, parseErr := url.Parse(link)
				if parseErr != nil {
					t.Errorf("authorization URL: %v", parseErr)
					return
				}
				provider.recordChallenge(authURL)
				callback := listenedAt(t, link) + "?" + url.Values{"code": {goodCode}, "state": {authURL.Query().Get("state")}}.Encode()
				go func() {
					statuses <- statusFromBrowser(callback)
				}()
			},
		})
		if err != nil {
			t.Fatalf("Authorize: %v", err)
		}
		if status := within(t, statuses); status != http.StatusOK {
			t.Fatalf("the browser got status %d for the callback, want 200 before the listener closed", status)
		}
	}
}

func strayConnection(t *testing.T, redirect string) {
	t.Helper()
	addr := strings.TrimSuffix(strings.TrimPrefix(redirect, "http://"), callbackPath)
	conn, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatalf("stray connection: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := conn.Close(); closeErr != nil {
			t.Errorf("close of the stray connection: %v", closeErr)
		}
	})
}

func TestAStrayConnectionDoesNotDelayTheAnswer(t *testing.T) {
	provider := newFakeProvider(t)
	type reply struct {
		status int
		at     time.Time
	}
	replies := make(chan reply, 1)
	_, err := Authorize(context.Background(), Request{
		Client:   loopbackClient(),
		Endpoint: provider.endpoint(),
		Wait:     testWait,
		Link: func(link string) {
			redirect := listenedAt(t, link)
			strayConnection(t, redirect)
			authURL, parseErr := url.Parse(link)
			if parseErr != nil {
				t.Errorf("authorization URL: %v", parseErr)
				return
			}
			provider.recordChallenge(authURL)
			callback := redirect + "?" + url.Values{"code": {goodCode}, "state": {authURL.Query().Get("state")}}.Encode()
			go func() {
				replies <- reply{status: statusFromBrowser(callback), at: time.Now()}
			}()
		},
	})
	returned := time.Now()
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	got := within(t, replies)
	if got.status != http.StatusOK {
		t.Fatalf("the browser got status %d, want 200", got.status)
	}
	if lag := returned.Sub(got.at); lag > 100*time.Millisecond {
		t.Fatalf("Authorize returned %v after the browser's answer: a stray connection delays the sign in", lag)
	}
}

func TestACancelledSignInDoesNotWaitForAStrayConnection(t *testing.T) {
	provider := newFakeProvider(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := time.Now()
	_, err := Authorize(ctx, Request{
		Client:   loopbackClient(),
		Endpoint: provider.endpoint(),
		Wait:     testWait,
		Link: func(link string) {
			strayConnection(t, listenedAt(t, link))
			cancel()
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Authorize = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(started); elapsed > 500*time.Millisecond {
		t.Fatalf("a cancelled sign in returned after %v: it waited for a stray connection", elapsed)
	}
}

func TestTheCallbackAnswerIsFlushedAndCompleteWhenTheHandlerReturns(t *testing.T) {
	const host = "127.0.0.1:9"
	answers := make(chan answer, 1)
	handler := callbackHandler("state-of-this-sign-in", []string{host}, answers, Pages{Success: "signed in", Failure: "not signed in"})
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+host+callbackPath+"?"+url.Values{"code": {goodCode}, "state": {"state-of-this-sign-in"}}.Encode(), http.NoBody)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if !recorder.Flushed {
		t.Fatal("the callback page was not flushed when its handler returned: the listener may close before the browser gets it")
	}
	if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Length") != strconv.Itoa(recorder.Body.Len()) {
		t.Fatalf("callback page = status %d, Content-Length %q for %d bytes, want a complete 200", recorder.Code, recorder.Header().Get("Content-Length"), recorder.Body.Len())
	}
	if !strings.Contains(recorder.Body.String(), "signed in") {
		t.Fatalf("callback page = %q, want the success text", recorder.Body.String())
	}
	if got := within(t, answers); got.err != nil || got.code != goodCode {
		t.Fatalf("the answer offered = %+v, want the code", got)
	}
}

type unwritableBrowser struct {
	*httptest.ResponseRecorder
}

func (unwritableBrowser) Write([]byte) (int, error) {
	return 0, errors.New("the browser closed the connection")
}

func (unwritableBrowser) FlushError() error {
	return errors.New("the browser closed the connection")
}

func TestAnAnswerIsOfferedEvenWhenTheBrowserCannotBeWritten(t *testing.T) {
	const host = "127.0.0.1:9"
	answers := make(chan answer, 1)
	handler := callbackHandler("state-of-this-sign-in", []string{host}, answers, Pages{Success: "signed in", Failure: "not signed in"})
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+host+callbackPath+"?"+url.Values{"code": {goodCode}, "state": {"state-of-this-sign-in"}}.Encode(), http.NoBody)
	handler.ServeHTTP(unwritableBrowser{httptest.NewRecorder()}, request)
	if got := within(t, answers); got.err != nil || got.code != goodCode {
		t.Fatalf("the answer = %+v, want the code: a page the browser cannot take must not fail the sign in", got)
	}
}

func TestAnAnswerSurvivesABrokenConnectionAfterTheCode(t *testing.T) {
	provider := newFakeProvider(t)
	tokens, err := Authorize(context.Background(), Request{
		Client:   loopbackClient(),
		Endpoint: provider.endpoint(),
		Wait:     testWait,
		Link: func(link string) {
			redirect := listenedAt(t, link)
			authURL, parseErr := url.Parse(link)
			if parseErr != nil {
				t.Errorf("authorization URL: %v", parseErr)
				return
			}
			provider.recordChallenge(authURL)
			addr := strings.TrimSuffix(strings.TrimPrefix(redirect, "http://"), callbackPath)
			conn, dialErr := (&net.Dialer{}).DialContext(context.Background(), "tcp", addr)
			if dialErr != nil {
				t.Errorf("dial: %v", dialErr)
				return
			}
			request := "GET " + callbackPath + "?" + url.Values{"code": {goodCode}, "state": {authURL.Query().Get("state")}}.Encode() + " HTTP/1.1\r\nHost: " + addr + "\r\nConnection: close\r\n\r\n"
			if _, writeErr := io.WriteString(conn, request); writeErr != nil {
				t.Errorf("write: %v", writeErr)
			}
			if linger, ok := conn.(*net.TCPConn); ok {
				if lingerErr := linger.SetLinger(0); lingerErr != nil {
					t.Errorf("SetLinger: %v", lingerErr)
				}
			}
			if closeErr := conn.Close(); closeErr != nil {
				t.Errorf("close: %v", closeErr)
			}
		},
	})
	if err != nil {
		t.Fatalf("Authorize after a broken connection that carried the code: %v", err)
	}
	if tokens.AccessToken != "AT-1" {
		t.Fatalf("tokens = %v, want the access token of the exchange", tokens)
	}
}

func TestTheBrowserReadsTheEscapedTextOfThePage(t *testing.T) {
	provider := newFakeProvider(t)
	pages := Pages{Success: `ok <b>"x"</b>`, Failure: "failed"}
	var page string
	var contentType string
	_, err := Authorize(context.Background(), Request{
		Client:   loopbackClient(),
		Endpoint: provider.endpoint(),
		Pages:    pages,
		Wait:     testWait,
		Link: func(link string) {
			redirect := listenedAt(t, link)
			authURL, parseErr := url.Parse(link)
			if parseErr != nil {
				t.Errorf("authorization URL: %v", parseErr)
				return
			}
			provider.recordChallenge(authURL)
			callback := redirect + "?" + url.Values{"code": {goodCode}, "state": {authURL.Query().Get("state")}}.Encode()
			page, contentType = pageFromBrowser(callback)
		},
	})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if contentType != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/html", contentType)
	}
	if want := html.EscapeString(pages.Success); !strings.Contains(page, want) {
		t.Fatalf("page = %q, want the escaped success text %q", page, want)
	}
	if strings.Contains(page, "<b>") || strings.Contains(page, "<script") {
		t.Fatalf("page = %q, the text must not be written as markup", page)
	}
}

func pageFromBrowser(target string) (string, string) {
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target, http.NoBody)
	if err != nil {
		return "", ""
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", ""
	}
	body, readErr := io.ReadAll(response.Body)
	closeErr := response.Body.Close()
	if readErr != nil || closeErr != nil {
		return "", ""
	}
	return string(body), response.Header.Get("Content-Type")
}

func TestTheCallbackPageCarriesTheHardeningHeaders(t *testing.T) {
	const host = "127.0.0.1:9"
	handler := callbackHandler("state-of-this-sign-in", []string{host}, make(chan answer, 1), Pages{Success: "signed in", Failure: "not signed in"})
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+host+callbackPath+"?"+url.Values{"code": {goodCode}, "state": {"state-of-this-sign-in"}}.Encode(), http.NoBody)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	want := map[string]string{
		"Cache-Control":           "no-store",
		"Content-Security-Policy": "default-src 'none'",
		"Referrer-Policy":         "no-referrer",
		"X-Content-Type-Options":  "nosniff",
	}
	for name, value := range want {
		if got := recorder.Header().Get(name); got != value {
			t.Fatalf("%s = %q, want %q", name, got, value)
		}
	}
}
