package usagefeed

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestProfileEnvFailureIsLoggedOncePerProfile(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)

	source := &payingAccounts{}
	failure := errors.New("unreadable env")
	source.reportProfileEnv("banyan", "work", failure)
	source.reportProfileEnv("banyan", "work", failure)
	source.reportProfileEnv("banyan", "home", failure)

	if count := strings.Count(logs.String(), "usage: profile env unavailable"); count != 2 {
		t.Fatalf("warnings = %d, want one per profile (2):\n%s", count, logs.String())
	}
}
