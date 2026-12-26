package host

import (
	"context"
	"testing"
	"time"
)

var openedClock = time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

func TestFollowDatesTheSalonItOpensWithTheInjectedClock(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	table.clock = func() time.Time { return openedClock }
	cmd := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage))
	if _, err := cmd.Run(context.Background(), followArgs(nil)); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("alpha")
	if got := sess.GatewayOpenedAt[followProbeKind]; got != "2026-12-26T10:00:00Z" {
		t.Fatalf("opening instant = %q, want the injected clock in RFC 3339 UTC", got)
	}
}

func TestAdoptedSalonCarriesNoOpeningInstantInTheHost(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	table.clock = func() time.Time { return openedClock }
	if _, err := adoptSalonRun(st, table)(context.Background(), followArgs(map[string]string{paramSalon: "ADOPTED-1"})); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("alpha")
	if at, ok := sess.GatewayOpenedAt[followProbeKind]; ok {
		t.Fatalf("adopted salon has opening instant %q, want none", at)
	}
	if sess.Salons[followProbeKind] != "ADOPTED-1" {
		t.Fatalf("adopted salon = %q, want ADOPTED-1", sess.Salons[followProbeKind])
	}
}
