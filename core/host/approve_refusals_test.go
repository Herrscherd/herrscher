package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
)

func TestAScopeConflictOnApproveIsGivenInFrench(t *testing.T) {
	input := contracts.Input{Args: map[string]string{paramSession: "true", "always": "true", "id": "p1"}}
	_, _, err := approvalview.AllowOperands(input)
	if !errors.Is(err, approvalview.ErrScopeConflict) {
		t.Fatalf("err = %v, want the scope conflict", err)
	}
	french := errortext.Localize(clitext.NewMessages(), i18n.French, err).Error()
	if want := "--session et --always sont deux portées : choisissez-en une"; french != want {
		t.Fatalf("french = %q, want %q", french, want)
	}
}
