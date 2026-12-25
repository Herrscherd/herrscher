package schedule

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAMissingScheduleCarriesItsNameInItsNotice(t *testing.T) {
	missing := &NotFoundError{Name: "nightly"}
	if got, want := missing.Error(), `no schedule named "nightly"`; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	notice := missing.Notice()
	if notice.Code != contracts.CodeScheduleNotFound {
		t.Fatalf("code = %s, want %s", notice.Code.Key(), contracts.CodeScheduleNotFound.Key())
	}
	if len(notice.Args) != 1 || notice.Args[0].Name() != "Name" || notice.Args[0].Value() != "nightly" {
		t.Fatalf("args = %v, want the name of the schedule", notice.Args)
	}
}

func TestATakenNameIsRefusedInTheLanguageOfTheCaller(t *testing.T) {
	taken := &ExistsError{Name: "nightly"}
	if got, want := taken.Error(), `a schedule named "nightly" already exists`; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	if got, want := taken.Phrase(clitext.NewMessages(), i18n.French), `une planification nommée "nightly" existe déjà`; got != want {
		t.Fatalf("Phrase(fr) = %q, want %q", got, want)
	}
}
