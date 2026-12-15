package host

import (
	"errors"
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestRequestNotWaitingNoticeCarriesTheRequest(t *testing.T) {
	err := &requestNotWaitingError{ID: "abc123"}
	notice := err.Notice()
	if notice.Code != contracts.CodeRequestNotWaiting {
		t.Fatalf("code = %s, want %s", notice.Code.Key(), contracts.CodeRequestNotWaiting.Key())
	}
	if got, want := fmt.Sprint(describeNoticeArgs(notice.Args)), fmt.Sprint([]string{"Request/1=abc123"}); got != want {
		t.Fatalf("args = %s, want %s", got, want)
	}
}

func TestChoiceRefusedIsATypedNoticeNamingTheSession(t *testing.T) {
	err := &choiceRefusedError{Name: "revue"}
	if got, want := err.Error(), `session "revue" did not take this choice`; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	notice := err.Notice()
	if notice.Code != contracts.CodeChoiceRefused {
		t.Fatalf("code = %s, want %s", notice.Code.Key(), contracts.CodeChoiceRefused.Key())
	}
	if got, want := fmt.Sprint(describeNoticeArgs(notice.Args)), fmt.Sprint([]string{"Name/1=revue"}); got != want {
		t.Fatalf("args = %s, want %s", got, want)
	}
	if !errors.Is(err, errNoPendingChoice) {
		t.Fatalf("the refusal lost its cause errNoPendingChoice")
	}
}

func TestChoiceRefusedRendersInTheCallerLanguage(t *testing.T) {
	messages := newHostMessages()
	err := &choiceRefusedError{Name: "revue"}
	if got, want := err.render(messages, i18n.French), "la session « revue » n'a pas pris ce choix"; got != want {
		t.Fatalf("french = %q, want %q", got, want)
	}
	if got, want := err.render(messages, i18n.English), `the session "revue" did not take this choice`; got != want {
		t.Fatalf("english = %q, want %q", got, want)
	}
}
