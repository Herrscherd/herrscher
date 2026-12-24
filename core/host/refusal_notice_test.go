package host

import (
	"context"
	"errors"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcpauth"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func noticeCode(err error) contracts.Code {
	return contracts.NoticeOf(err).Code
}

func TestSessionPickMalformedAnswerNoticeCarriesItsCode(t *testing.T) {
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	p := newTestPendingApproval("alpha")
	release := registerTestApproval(t, approvalTab, p)
	defer release()

	cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
	_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "alpha", "value": approvalPickPrefix + p.id + ":bogus"}})
	if got := noticeCode(err); got != contracts.CodeApprovalPickMalformed {
		t.Fatalf("notice code = %v, want %v", got, contracts.CodeApprovalPickMalformed)
	}
	if !errors.Is(err, errApprovalPickMalformed) {
		t.Fatalf("err = %v, want it to wrap errApprovalPickMalformed", err)
	}
	if got := noticeArg(t, contracts.NoticeOf(err), clitext.ParamName); got != "alpha" {
		t.Fatalf("notice %s = %q, want the session", paramName, got)
	}
}

func TestSessionPickAnotherSessionsApprovalNoticeCarriesItsCode(t *testing.T) {
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	p := newTestPendingApproval("alpha")
	release := registerTestApproval(t, approvalTab, p)
	defer release()

	cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
	_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "beta", "value": approvalPickPrefix + p.id + ":allow"}})
	if got := noticeCode(err); got != contracts.CodeApprovalPickNotOwned {
		t.Fatalf("notice code = %v, want %v", got, contracts.CodeApprovalPickNotOwned)
	}
	if !errors.Is(err, errApprovalNotOwned) {
		t.Fatalf("err = %v, want it to wrap errApprovalNotOwned", err)
	}
	if got := noticeArg(t, contracts.NoticeOf(err), clitext.ParamName); got != "beta" {
		t.Fatalf("notice %s = %q, want the session that asked", paramName, got)
	}
}

func TestApproveAskWithoutTokenNoticeCarriesItsCode(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	sessionTab.issueToken("s1")
	_, err := approveAskWithToken(t, sessionTab, "", "s1")
	if got := noticeCode(err); got != contracts.CodeApproveAskUnauthenticated {
		t.Fatalf("notice code = %v, want %v", got, contracts.CodeApproveAskUnauthenticated)
	}
	if !errors.Is(err, errApproveAskUnauthenticated) {
		t.Fatalf("err = %v, want it to wrap errApproveAskUnauthenticated", err)
	}
	if got := noticeArg(t, contracts.NoticeOf(err), clitext.ParamName); got != "s1" {
		t.Fatalf("notice %s = %q, want the session", paramName, got)
	}
}

func TestMCPHeaderRefusalsCarryTheirCodes(t *testing.T) {
	provider, _ := oauthProviderServing(t, "AT-owner")
	plain := "http://" + provider.URL[len("https://"):] + "/mcp"
	cases := []struct {
		name    string
		token   string
		session string
		setup   func(fx headerFixture)
		want    contracts.Code
		cause   error
	}{
		{
			name:    "caller without the session token",
			token:   "forged",
			session: headerOwnerSession,
			want:    contracts.CodeMCPHeaderUnauthenticated,
			cause:   errMCPHeaderUnauthenticated,
		},
		{
			name:    "another person's session",
			session: headerOtherSession,
			want:    contracts.CodeMCPHeaderNotYours,
			cause:   errMCPHeaderNotYours,
		},
		{
			name:    "plain HTTP server",
			session: headerOwnerSession,
			setup: func(fx headerFixture) {
				if _, err := fx.store.UpdateMCPServer(oauthTestServer, func(server *state.MCPServer) { server.URL = plain }); err != nil {
					t.Fatalf("UpdateMCPServer: %v", err)
				}
			},
			want:  contracts.CodeMCPHeaderInsecure,
			cause: mcpauth.ErrInsecureServer,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := newHeaderFixture(t, provider, freshTokens())
			if tc.setup != nil {
				tc.setup(fx)
			}
			token := tc.token
			if token == "" {
				token = fx.sessions.issueToken(tc.session)
			}
			_, err := runHeader(t, fx, token, tc.session)
			if got := noticeCode(err); got != tc.want {
				t.Fatalf("notice code = %v, want %v (err %v)", got, tc.want, err)
			}
			if !errors.Is(err, tc.cause) {
				t.Fatalf("err = %v, want it to wrap %v", err, tc.cause)
			}
		})
	}
}

func TestMCPHeaderUnavailableNoticeCarriesItsCode(t *testing.T) {
	fx := newHeaderFixture(t, stallingProvider(t), expiredTokens())
	_, err := runHeader(t, fx, fx.sessions.issueToken(headerOwnerSession), headerOwnerSession)
	if got := noticeCode(err); got != contracts.CodeMCPHeaderUnavailable {
		t.Fatalf("notice code = %v, want %v", got, contracts.CodeMCPHeaderUnavailable)
	}
	if !errors.Is(err, errMCPHeaderUnavailable) {
		t.Fatalf("err = %v, want it to wrap errMCPHeaderUnavailable", err)
	}
}
