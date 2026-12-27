package oneshot

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAGateRunsADeliveryOutsideItsLock(t *testing.T) {
	gate := NewGate("api", unheard)
	outsideLock := false
	gate.Admit(clitext.SeedLateEvent, func() {
		outsideLock = gate.mu.TryLock()
		if outsideLock {
			gate.mu.Unlock()
		}
	})
	if !outsideLock {
		t.Fatal("the delivery ran under the lock of the gate: a slow one would block the others at the door")
	}
}

func TestAGateSerializesItsDeliveries(t *testing.T) {
	gate := NewGate("api", unheard)
	overlapped := false
	gate.Admit(clitext.SeedLateEvent, func() {
		if gate.deliverMu.TryLock() {
			gate.deliverMu.Unlock()
			overlapped = true
		}
	})
	if overlapped {
		t.Fatal("a second delivery could run during the first one")
	}
}

func TestARefusedDeliveryWarnsOncePerKindWithTheSession(t *testing.T) {
	var heard warnings
	gate := NewGate("window", heard.warn)
	gate.Shut()
	refused := func() { t.Fatal("a delivery reached the session after the gate shut") }
	gate.Admit(clitext.SeedLateEvent, refused)
	gate.Admit(clitext.SeedLateEvent, refused)
	gate.Admit(clitext.SeedLateResume, refused)
	gate.Admit(clitext.SeedLateResume, refused)

	if len(heard.told) != 2 || heard.told[0].key != clitext.SeedLateEvent || heard.told[1].key != clitext.SeedLateResume {
		t.Fatalf("warnings = %+v, want the late event then the late resume token, once each", heard.told)
	}
	for _, told := range heard.told {
		if told.params[clitext.ParamName] != "window" {
			t.Fatalf("warning %+v does not name the session", told)
		}
	}
}
