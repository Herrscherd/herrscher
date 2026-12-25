package approvalhook

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/approvalsock"
	"github.com/Herrscherd/herrscher-contracts/echotest"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

func approvalSocket(t *testing.T) string {
	t.Helper()
	return runtimetest.SocketPath(t, "approval.sock")
}

func servedBy(t *testing.T, asker contracts.ApprovalAsker) string {
	t.Helper()
	path := approvalSocket(t)
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	served := make(chan error, 1)
	go func() {
		served <- approvalsock.Serve(ctx, path, asker, approvalsock.WithErrorHandler(func(error) {}))
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-served; err != nil {
			t.Errorf("serve: %v", err)
		}
	})
	awaitListener(t, path)
	return path
}

func awaitListener(t *testing.T, path string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		conn, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
		if err == nil {
			obs.CloseRead(conn)
			return
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			t.Fatalf("the approval socket never accepted: %v", err)
		}
	}
}

func listening(t *testing.T) (net.Listener, string) {
	t.Helper()
	path := approvalSocket(t)
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { obs.CloseRead(listener) })
	return listener, path
}

func printing(t *testing.T, answer func(id string) string) string {
	t.Helper()
	listener, path := listening(t)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer obs.CloseRead(conn)
		line, err := bufio.NewReader(conn).ReadString('\n')
		if err != nil {
			return
		}
		var request contracts.ApprovalRequest
		if json.Unmarshal([]byte(line), &request) != nil {
			return
		}
		_, err = io.WriteString(conn, answer(request.ID)+"\n")
		obs.LogCleanup(err)
	}()
	return path
}

func TestTheApprovalSocketIsAskedInPlaceOfTheDaemon(t *testing.T) {
	asked := make(chan contracts.ApprovalRequest, 1)
	path := servedBy(t, func(_ context.Context, request contracts.ApprovalRequest) contracts.ApprovalAnswer {
		asked <- request
		return contracts.ApprovalAnswer{ID: request.ID, Decision: contracts.DecisionAllow}
	})
	got := answerOf(t.Context(), t, bashPayload, overSocket(path))
	if request := <-asked; request.Tool != "Bash" || request.Subject != "git push" || request.ID == "" {
		t.Fatalf("request %+v, want Bash with subject git push and an ID", request)
	}
	if got.decision != "allow" {
		t.Fatalf("decision %q, want allow", got.decision)
	}
}

func TestTheReasonOfADenialComesFromTheApprovalSocket(t *testing.T) {
	path := servedBy(t, func(_ context.Context, request contracts.ApprovalRequest) contracts.ApprovalAnswer {
		return contracts.ApprovalAnswer{ID: request.ID, Decision: contracts.DecisionDeny, Reason: "use make clean"}
	})
	got := answerOf(t.Context(), t, bashPayload, overSocket(path))
	if got.decision != "deny" || got.reason != "use make clean" {
		t.Fatalf("got %q/%q, want deny/use make clean", got.decision, got.reason)
	}
	if got.warned != "" {
		t.Fatalf("the warning is %q, want none for a denial with its reason", got.warned)
	}
}

func TestADenialWithoutAReasonGetsTheGenericText(t *testing.T) {
	deny := func(_ context.Context, request contracts.ApprovalRequest) contracts.ApprovalAnswer {
		return contracts.ApprovalAnswer{ID: request.ID, Decision: contracts.DecisionDeny}
	}
	t.Run("english", func(t *testing.T) {
		assertRefused(t, answerOf(t.Context(), t, bashPayload, overSocket(servedBy(t, deny))), "herrscher: this tool call was denied, and the approval gave no reason")
	})
	t.Run("french", func(t *testing.T) {
		assertRefused(t, answerOf(t.Context(), t, bashPayload, overSocket(servedBy(t, deny)), inFrench), "herrscher : cet appel d'outil a été refusé, et l'approbation n'a donné aucune raison")
	})
}

func TestTheHookRefusesAnAnswerItCannotTrust(t *testing.T) {
	for _, tt := range []struct {
		name   string
		answer func(id string) string
		want   string
	}{
		{
			name: "another request",
			answer: func(string) string {
				return fmt.Sprintf(`{"ID":"someone-else","Decision":"allow","protocol":%d}`, protocol.Version)
			},
			want: "herrscher: the approval socket answered another request, so this tool call is refused",
		},
		{
			name: "another protocol version",
			answer: func(string) string {
				return fmt.Sprintf(`{"ID":"any","Decision":"allow","protocol":%d}`, protocol.Version+1)
			},
			want: "herrscher: the approval socket speaks another protocol version, so this tool call is refused",
		},
		{
			name:   "an unknown decision",
			answer: func(id string) string { return `{"ID":"` + id + `","Decision":"maybe"}` },
			want:   "herrscher: the approval socket sent an unknown decision, so this tool call is refused",
		},
		{
			name:   "not json",
			answer: func(string) string { return echotest.Probe },
			want:   "herrscher: could not read the approval answer, so this tool call is refused",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := answerOf(t.Context(), t, bashPayload, overSocket(printing(t, tt.answer)))
			assertRefused(t, got, tt.want)
			echotest.RequireNoSecretFragment(t, got.raw, echotest.Probe)
		})
	}
}

func TestTheHookRefusesWhenTheApprovalSocketIsUnreachable(t *testing.T) {
	got := answerOf(t.Context(), t, bashPayload, overSocket(approvalSocket(t)))
	if got.decision != "deny" || !strings.Contains(got.reason, "could not answer") || got.warned != got.reason {
		t.Fatalf("got %+v, want a refusal saying that the approval socket could not answer", got)
	}
}

func TestTheHookRefusesARequestOverTheSocketBound(t *testing.T) {
	oversized := `{"hook_event_name":"PreToolUse","tool_name":"` + strings.Repeat("a", 70<<10) + `","tool_input":{}}`
	assertRefused(t, answerOf(t.Context(), t, oversized, overSocket(approvalSocket(t))), "herrscher: the approval request is over the size limit, so this tool call is refused")
}

func TestTheHookRefusesACallCancelledBeforeTheSocketAnswers(t *testing.T) {
	_, path := listening(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	assertRefused(t, answerOf(ctx, t, bashPayload, overSocket(path)), "herrscher: the approval was cancelled before an answer came, so this tool call is refused")
}

func TestASocketFailureNamesItsCause(t *testing.T) {
	for _, tt := range []struct {
		name string
		err  error
		want clitext.Key
	}{
		{name: "foreign peer", err: approvalsock.ErrForeignPeer, want: clitext.HookApprovalForeignPeer},
		{name: "unreadable answer", err: approvalsock.ErrUnreadableAnswer, want: clitext.HookApprovalAnswerUnreadable},
		{name: "oversized request", err: approvalsock.ErrRequestTooLarge, want: clitext.HookApprovalRequestTooLarge},
		{name: "unclassified", err: errors.New("dial approval socket"), want: clitext.HookApprovalSocketFailed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := socketFailureKey(fmt.Errorf("ask: %w", tt.err)); got != tt.want {
				t.Fatalf("key = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestARefusalOfTheTransportHasItsTextInEnglishAndFrench(t *testing.T) {
	messages := clitext.NewMessages()
	for _, tt := range []struct {
		code    contracts.ApprovalRefusal
		english string
		french  string
	}{
		{
			contracts.RefusalInvalid,
			"herrscher: this approval was refused because its request or its answer was malformed",
			"herrscher : cette approbation a été refusée, sa demande ou sa réponse était mal formée",
		},
		{
			contracts.RefusalTooLarge,
			"herrscher: this approval was refused because a message exceeded its size limit",
			"herrscher : cette approbation a été refusée, un message dépassait sa taille limite",
		},
		{
			contracts.RefusalTooMany,
			"herrscher: this approval was refused because the transport already has its maximum of approvals waiting",
			"herrscher : cette approbation a été refusée, le transport a déjà le maximum d'approbations en attente",
		},
		{
			contracts.RefusalNoAsker,
			"herrscher: this approval was refused because no one was available to answer it",
			"herrscher : cette approbation a été refusée, personne n'était disponible pour y répondre",
		},
		{
			contracts.RefusalCancelled,
			"herrscher: this approval was refused because it was cancelled before anyone answered",
			"herrscher : cette approbation a été refusée, elle a été annulée avant qu'une réponse arrive",
		},
		{
			contracts.RefusalDeadline,
			"herrscher: this approval was refused because its time ran out before anyone answered",
			"herrscher : cette approbation a été refusée, son délai est écoulé avant toute réponse",
		},
		{
			contracts.RefusalStreamClosed,
			"herrscher: this approval was refused because the connection closed before anyone answered",
			"herrscher : cette approbation a été refusée, la connexion s'est fermée avant toute réponse",
		},
		{
			contracts.RefusalSendFailed,
			"herrscher: this approval was refused because its answer could not be sent back",
			"herrscher : cette approbation a été refusée, sa réponse n'a pas pu être renvoyée",
		},
		{
			contracts.RefusalUnclassified,
			"herrscher: this approval was refused by the transport for a cause it cannot name",
			"herrscher : cette approbation a été refusée par le transport, pour une cause qu'il ne sait pas nommer",
		},
		{
			"martian",
			"herrscher: this approval was refused by the transport for a reason this version does not know",
			"herrscher : cette approbation a été refusée par le transport, pour une raison que cette version ne connaît pas",
		},
	} {
		t.Run(string(tt.code), func(t *testing.T) {
			if got := messages.For(i18n.English).Text(refusalKey(tt.code), nil); got != tt.english {
				t.Errorf("in english = %q, want %q", got, tt.english)
			}
			if got := messages.For(i18n.French).Text(refusalKey(tt.code), nil); got != tt.french {
				t.Errorf("in french = %q, want %q", got, tt.french)
			}
		})
	}
}

func TestACallRefusedByTheTransportSaysWhy(t *testing.T) {
	tooMany := func(_ context.Context, request contracts.ApprovalRequest) contracts.ApprovalAnswer {
		answer, err := contracts.RefusedAnswer(request.ID, contracts.RefusalTooMany)
		if err != nil {
			t.Errorf("RefusedAnswer: %v", err)
		}
		return answer
	}
	unknown := func(_ context.Context, request contracts.ApprovalRequest) contracts.ApprovalAnswer {
		return contracts.ApprovalAnswer{ID: request.ID, Decision: contracts.DecisionDeny, Refusal: "martian"}
	}
	t.Run("a known cause in french", func(t *testing.T) {
		assertRefused(t, answerOf(t.Context(), t, bashPayload, overSocket(servedBy(t, tooMany)), inFrench), "herrscher : cette approbation a été refusée, le transport a déjà le maximum d'approbations en attente")
	})
	t.Run("a known cause in english", func(t *testing.T) {
		assertRefused(t, answerOf(t.Context(), t, bashPayload, overSocket(servedBy(t, tooMany))), "herrscher: this approval was refused because the transport already has its maximum of approvals waiting")
	})
	t.Run("a cause this version does not know", func(t *testing.T) {
		assertRefused(t, answerOf(t.Context(), t, bashPayload, overSocket(servedBy(t, unknown))), "herrscher: this approval was refused by the transport for a reason this version does not know")
	})
}
