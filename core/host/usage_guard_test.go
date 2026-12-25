package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestAttachOneShotTapsRecordsTheUsageOfTheSeed(t *testing.T) {
	var recorded []usage.Record
	var owner string
	runtime := oneShotSeedRuntime{asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), recordUsage: func(_ context.Context, sess state.Session, records []usage.Record) {
		owner = sess.Name
		recorded = append(recorded, records...)
	}}
	driver := delivering(&sessionDriver{audience: followedBy(), messages: clitext.NewMessages(), persists: newPersistWrites()})

	attachOneShotTaps(driver, state.Session{Person: authz.LocalPersonID, Name: "seed-a"}, runtime)
	driver.sink.Usage(t.Context(), []usage.Record{{In: 7, Out: 3, Cost: 0.02}})

	if owner != "seed-a" || len(recorded) != 1 || recorded[0].In != 7 {
		t.Fatalf("one-shot usage not recorded for its session: owner %q, records %+v", owner, recorded)
	}
}

func TestProfileEnvFailureIsLoggedOncePerProfile(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)

	source := &usageAccounts{}
	failure := errors.New("unreadable env")
	source.reportProfileEnv("banyan", "work", failure)
	source.reportProfileEnv("banyan", "work", failure)
	source.reportProfileEnv("banyan", "home", failure)

	if count := strings.Count(logs.String(), "usage: profile env unavailable"); count != 2 {
		t.Fatalf("warnings = %d, want one per profile (2):\n%s", count, logs.String())
	}
}
