package clitext

import (
	"maps"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestTheCountedConnectorMessagesSayTheirCountAtZeroAndOne(t *testing.T) {
	messages := NewMessages()
	keys := map[Key]Params{
		HostConnectorPruned:        {ParamBytes: 0},
		HostConnectorLogUnreadable: {},
		HostConnectorLogSuppressed: {},
		HealthConnectorFacts:       {ParamVersion: "tool vX", ParamName: "drives"},
		HealthConnectorNoTool:      {ParamCommand: "tool", ParamName: "drives"},
		HealthConnectorCount:       {ParamName: "drives"},
	}
	for _, lang := range []i18n.Language{i18n.French, i18n.English} {
		for key, params := range keys {
			for _, count := range []int{0, 1, 2} {
				text := countedText(t, messages, lang, key, params, count)
				if !strings.Contains(text, strconv.Itoa(count)) || (count == 0 && strings.Contains(text, "1")) {
					t.Errorf("%s %v at %d = %q, want the count %d", key, lang, count, text, count)
				}
			}
		}
	}
}

func countedText(t *testing.T, messages *Messages, lang i18n.Language, key Key, params Params, count int) string {
	t.Helper()
	withCount := Params{}
	maps.Copy(withCount, params)
	withCount[ParamCount] = count
	text, err := messages.Text(lang, key, withCount)
	if err != nil {
		t.Fatalf("%s %v at %d: %v", key, lang, count, err)
	}
	return text
}
