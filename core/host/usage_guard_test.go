package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestAttachOneShotTapsRecordsTheUsageOfTheSeed(t *testing.T) {
	var recorded []usage.Record
	var owner string
	runtime := oneShotSeedRuntime{desk: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), recordUsage: func(_ context.Context, sess state.Session, records []usage.Record) {
		owner = sess.Name
		recorded = append(recorded, records...)
	}}
	driver := &sessionDriver{messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites()}

	attachOneShotTaps(driver, state.Session{Person: state.LocalPersonID, Name: "seed-a"}, runtime)
	driver.sink.Usage(t.Context(), []usage.Record{{In: 7, Out: 3, Cost: 0.02}})

	if owner != "seed-a" || len(recorded) != 1 || recorded[0].In != 7 {
		t.Fatalf("one-shot usage not recorded for its session: owner %q, records %+v", owner, recorded)
	}
}

func TestUsageRangeAndAccountRefuseEmptyValues(t *testing.T) {
	if _, err := usageRange(contracts.Input{Args: map[string]string{UsageParamRange: ""}}); !errors.Is(err, usage.ErrEmptyValue) {
		t.Fatalf("empty range error = %v, want ErrEmptyValue", err)
	}
	if _, err := usageAccount(contracts.Input{Args: map[string]string{UsageParamAccount: ""}}); !errors.Is(err, usage.ErrEmptyValue) {
		t.Fatalf("empty account error = %v, want ErrEmptyValue", err)
	}
	if rng, err := usageRange(contracts.Input{}); err != nil || rng != usage.DefaultRange() {
		t.Fatalf("absent range = %v, %v; want the default range", rng, err)
	}
	if key, err := usageAccount(contracts.Input{}); err != nil || key != (usage.AccountKey{}) {
		t.Fatalf("absent account = %+v, %v; want the zero key", key, err)
	}
}

func TestProfileEnvFailureIsLoggedOncePerProfile(t *testing.T) {
	logs := captureDefaultLog(t)

	source := &usageSource{}
	failure := errors.New("unreadable env")
	source.reportProfileEnv("banyan", "work", failure)
	source.reportProfileEnv("banyan", "work", failure)
	source.reportProfileEnv("banyan", "home", failure)

	if count := strings.Count(logs.String(), "usage: profile env unavailable"); count != 2 {
		t.Fatalf("warnings = %d, want one per profile (2):\n%s", count, logs.String())
	}
}
