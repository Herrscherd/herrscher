package mcpcmd_test

import (
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpauth"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

const (
	refusedSubject = "feat"
	refusedServer  = "docs"
)

type phrase struct {
	refusal mcpregistry.Refusal
	key     clitext.Key
	params  clitext.Params
	cause   error
}

func about(param string) clitext.Params {
	return clitext.Params{param: refusedSubject}
}

func phrases() []phrase {
	variable := clitext.Params{clitext.ParamServer: refusedServer, clitext.ParamKey: refusedSubject}
	named, from := about(clitext.ParamName), about(clitext.ParamFrom)
	return []phrase{
		{refusal: mcpregistry.RefusedNoName, key: clitext.MCPErrNoName},
		{refusal: mcpregistry.RefusedName, key: clitext.MCPErrName, params: named},
		{refusal: mcpregistry.RefusedUnknown, key: clitext.MCPErrUnknown, params: named},
		{refusal: mcpregistry.RefusedExists, key: clitext.MCPErrExists, params: named},
		{refusal: mcpregistry.RefusedDisabled, key: clitext.MCPErrDisabled, params: named},
		{refusal: mcpregistry.RefusedTransport, key: clitext.MCPErrTransport, params: clitext.Params{clitext.ParamTransport: refusedSubject, clitext.ParamChoices: "stdio, http"}},
		{refusal: mcpregistry.RefusedTarget, key: clitext.MCPErrTarget},
		{refusal: mcpregistry.RefusedEnvKey, key: clitext.MCPErrEnvEquals, params: variable, cause: &mcp.InvalidEnvKeyError{Server: refusedServer, Key: refusedSubject, Reason: mcp.EnvKeyEquals}},
		{refusal: mcpregistry.RefusedEnvNewline, key: clitext.MCPErrEnvValueNewline, params: variable},
		{refusal: mcpregistry.RefusedEnvNUL, key: clitext.MCPErrEnvValueNUL, params: variable},
		{refusal: mcpregistry.RefusedEnvShort, key: clitext.MCPErrEnvShort, params: variable},
		{refusal: mcpregistry.RefusedNoTool, key: clitext.MCPErrNoTool},
		{refusal: mcpregistry.RefusedTool, key: clitext.MCPErrTool, params: about(clitext.ParamTool)},
		{refusal: mcpregistry.RefusedToolRule, key: clitext.MCPErrToolRule, params: clitext.Params{clitext.ParamRule: refusedSubject, clitext.ParamChoices: clitext.Choices(mcpcmd.ToolRuleNames())}},
		{refusal: mcpregistry.RefusedTargets, key: clitext.MCPErrScope},
		{refusal: mcpregistry.RefusedImportRead, key: clitext.MCPErrImportRead, params: from},
		{refusal: mcpregistry.RefusedImportLink, key: clitext.MCPErrImportLink, params: from},
		{refusal: mcpregistry.RefusedImportNotFile, key: clitext.MCPErrImportNotFile, params: from},
		{refusal: mcpregistry.RefusedImportTooLarge, key: clitext.MCPErrImportTooLarge, params: from},
		{refusal: mcpregistry.RefusedImportParse, key: clitext.MCPErrImportParse, params: from, cause: errors.New("no server")},
		{refusal: mcpregistry.RefusedVault, key: clitext.MCPErrEnvMissing, params: variable, cause: &mcp.MissingEnvError{Server: refusedServer, Key: refusedSubject}},
		{refusal: mcpregistry.RefusedForget, key: clitext.MCPErrForget, params: named},
		{refusal: mcpregistry.RefusedNotRemote, key: clitext.MCPErrConnectNotRemote, params: named},
		{refusal: mcpregistry.RefusedOtherOwner, key: clitext.MCPErrConnectOtherOwner, params: named},
		{refusal: mcpregistry.RefusedConnect, key: clitext.MCPErrConnectNoPKCE, cause: mcpauth.ErrNoPKCE},
		{refusal: mcpregistry.RefusedSignInExpired, key: clitext.MCPErrOAuthExpired, params: named},
		{refusal: mcpregistry.RefusedProvider, key: clitext.MCPErrOAuthUnavailable, params: named},
	}
}

func TestExplainSaysEveryRefusalInTheLanguageOfTheCaller(t *testing.T) {
	messages := clitext.NewMessages()
	for _, said := range phrases() {
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			want, err := messages.Text(lang, said.key, said.params)
			if err != nil {
				t.Fatal(err)
			}
			refused := &mcpregistry.RefusedError{Refusal: said.refusal, Subject: refusedSubject, Server: refusedServer, Cause: said.cause}
			explained := mcpcmd.Explain(messages, lang, refused)
			if !strings.Contains(explained.Error(), want) {
				t.Errorf("%s in %s = %q, want %q", said.refusal, lang, explained, want)
			}
			if !errors.Is(explained, refused) {
				t.Errorf("%s in %s lost the refusal it explains", said.refusal, lang)
			}
		}
	}
}

func TestExplainGivesTheHeaderHelperANoticeItCanTranslate(t *testing.T) {
	cases := []struct {
		refusal mcpregistry.Refusal
		code    contracts.Code
	}{
		{refusal: mcpregistry.RefusedImportTracked, code: contracts.CodeMCPImportTracked},
		{refusal: mcpregistry.RefusedCaller, code: contracts.CodeMCPHeaderUnauthenticated},
		{refusal: mcpregistry.RefusedHeaders, code: contracts.CodeMCPHeaderNotYours},
		{refusal: mcpregistry.RefusedHeadersProvider, code: contracts.CodeMCPHeaderUnavailable},
		{refusal: mcpregistry.RefusedHeadersTransport, code: contracts.CodeMCPHeaderInsecure},
	}
	for _, tc := range cases {
		refusal, code := tc.refusal, tc.code
		refused := &mcpregistry.RefusedError{Refusal: refusal, Subject: refusedSubject}
		explained := mcpcmd.Explain(clitext.NewMessages(), i18n.French, refused)
		noticed, ok := errors.AsType[contracts.NoticeError](explained)
		if !ok {
			t.Errorf("%s = %v, want a typed notice", refusal, explained)
			continue
		}
		notice := noticed.Notice()
		if notice.Code != code || len(notice.Args) != 1 || notice.Args[0].Value() != refusedSubject {
			t.Errorf("%s notice = %+v, want code %v about %s", refusal, notice, code, refusedSubject)
		}
		if !errors.Is(explained, refused) {
			t.Errorf("%s lost the refusal it explains", refusal)
		}
	}
}

func TestExplainSaysWhyASignInStopped(t *testing.T) {
	keys := map[error]clitext.Key{
		oauthflow.ErrForbiddenAddress:  clitext.MCPErrConnectForbidden,
		mcpauth.ErrInsecureServer:      clitext.MCPErrConnectInsecure,
		mcpauth.ErrNoResourceMetadata:  clitext.MCPErrConnectNoMetadata,
		mcpauth.ErrNoAuthServer:        clitext.MCPErrConnectNoAuthServer,
		mcpauth.ErrNoRegistration:      clitext.MCPErrConnectNoRegistration,
		mcpauth.ErrConfidentialClient:  clitext.MCPErrConnectConfidential,
		mcpauth.ErrRegistrationRefused: clitext.MCPErrConnectRegistration,
		oauthflow.ErrFlowBusy:          clitext.MCPErrConnectBusy,
		oauthflow.ErrLoopbackBusy:      clitext.MCPErrConnectLoopback,
	}
	messages := clitext.NewMessages()
	for cause, key := range keys {
		want, err := messages.Text(i18n.English, key, nil)
		if err != nil {
			t.Fatal(err)
		}
		refused := &mcpregistry.RefusedError{Refusal: mcpregistry.RefusedConnect, Subject: refusedSubject, Cause: cause}
		if got := mcpcmd.Explain(messages, i18n.English, refused); !strings.Contains(got.Error(), want) {
			t.Errorf("%v = %q, want %q", cause, got, want)
		}
	}
}

func TestExplainSpeaksForEachPartOfAJoinedError(t *testing.T) {
	failure := errors.New("the disk is full")
	refused := &mcpregistry.RefusedError{Refusal: mcpregistry.RefusedForget, Subject: refusedSubject}
	want, err := clitext.NewMessages().Text(i18n.French, clitext.MCPErrForget, about(clitext.ParamName))
	if err != nil {
		t.Fatal(err)
	}
	explained := mcpcmd.Explain(clitext.NewMessages(), i18n.French, errors.Join(failure, refused))
	if !strings.Contains(explained.Error(), want) || !errors.Is(explained, failure) || !errors.Is(explained, refused) {
		t.Fatalf("explained = %q, want %q and both errors kept", explained, want)
	}
}

func TestExplainEscapesTheSubject(t *testing.T) {
	explained := mcpcmd.Explain(clitext.NewMessages(), i18n.English, &mcpregistry.RefusedError{Refusal: mcpregistry.RefusedUnknown, Subject: "a\x1b[31mb"})
	if strings.Contains(explained.Error(), "\x1b") {
		t.Fatalf("explained = %q, want no terminal sequence", explained)
	}
}

func TestExplainLeavesAnyOtherErrorAlone(t *testing.T) {
	failure := errors.New("the store is gone")
	if got := mcpcmd.Explain(clitext.NewMessages(), i18n.English, failure); !errors.Is(got, failure) || got.Error() != failure.Error() {
		t.Fatalf("Explain = %v, want %v itself", got, failure)
	}
}
