//go:build !windows

package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/connectors"
)

func TestAMailboxGrantRefusesEveryLevelAboveItWithoutAQuestion(t *testing.T) {
	for _, tc := range []struct {
		name   string
		access connectors.Access
		argv   []string
	}{
		{"read refuses draft", connectors.AccessRead, []string{"mail", "draft", "mbox", "Drafts"}},
		{"read refuses send", connectors.AccessRead, []string{"mail", "send", "mbox"}},
		{"write refuses send", connectors.AccessWrite, []string{"mail", "send", "mbox"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := newMailRig(t, tc.access)
			rig.refusedWithoutAQuestion(t, tc.argv...)
			if rig.mail.Drafts() != 0 || rig.mail.Sends() != 0 {
				t.Fatalf("drafts = %d, sends = %d, want the refused call never to reach the plugin", rig.mail.Drafts(), rig.mail.Sends())
			}
		})
	}
}
