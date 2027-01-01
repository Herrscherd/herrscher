package host

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state/postureview"
)

func TestEachPartOfAPostureLeftOutIsWarnedAbout(t *testing.T) {
	t.Parallel()
	cause := errors.New("it means nothing")
	told := make(map[string]bool)
	for _, trouble := range []postureview.Trouble{
		{Kind: postureview.TroubleLockedRule, Rule: "banyan", Cause: cause},
		{Kind: postureview.TroubleStoredRule, Rule: "banyan", Cause: cause},
		{Kind: postureview.TroubleAgentFile, Path: "banyan", Cause: cause},
		{Kind: postureview.TroubleAgentRule, Path: "banyan", Cause: cause},
	} {
		var warnings strings.Builder
		warnPosture(clitext.NewMessages(), testLanguage(), &warnings, trouble)
		warning := warnings.String()
		if !strings.Contains(warning, "banyan") || !strings.Contains(warning, cause.Error()) {
			t.Errorf("warning of %+v = %q, want what was left out and why", trouble, warning)
		}
		told[warning] = true
	}
	if len(told) != 4 {
		t.Errorf("%d different warnings, want one for each kind", len(told))
	}
}
