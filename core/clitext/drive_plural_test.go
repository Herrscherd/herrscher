package clitext

import (
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestTheCountedDriveMessagesSayTheirCountAtZeroAndOne(t *testing.T) {
	messages := NewMessages()
	keys := map[Key]Params{
		HostDrivePruned:        {ParamBytes: 0},
		HostDriveLogUnreadable: {},
		HostDriveLogSuppressed: {},
		HealthDrivesFacts:      {ParamVersion: "rclone vX"},
		HealthDrivesNoRclone:   {ParamCommand: "rclone"},
	}
	for _, lang := range []i18n.Language{i18n.French, i18n.English} {
		for key, params := range keys {
			for _, count := range []int{0, 1, 2} {
				withCount := Params{ParamCount: count}
				for name, value := range params {
					withCount[name] = value
				}
				text, err := messages.Text(lang, key, withCount)
				if err != nil {
					t.Fatalf("%s %v at %d: %v", key, lang, count, err)
				}
				if !strings.Contains(text, strconv.Itoa(count)) || (count == 0 && strings.Contains(text, "1")) {
					t.Errorf("%s %v at %d = %q, want the count %d", key, lang, count, text, count)
				}
			}
		}
	}
}
