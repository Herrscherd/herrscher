package host

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

func connectionLogRecord(t *testing.T, fieldsCut bool) json.RawMessage {
	t.Helper()
	call := keyproxy.Call{
		Time:       time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC),
		Connection: "provider:arbor",
		Method:     "POST",
		Path:       "/v1/messages",
		Level:      contracts.LevelWrite,
		Outcome:    keyproxy.OutcomeDone,
		Status:     200,
		FieldsCut:  fieldsCut,
	}
	raw, err := json.Marshal(call)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestConnectionLogTextMarksACallWhoseFieldWasCut(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		cliMessages := clitext.NewMessages()
		marker := replyText(cliMessages, lang).Text(clitext.HostConnectionLogCut, nil)
		records := []json.RawMessage{connectionLogRecord(t, true), connectionLogRecord(t, false)}

		text, err := formatConnectionLogRows(cliMessages, lang, records)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(text, "\n")
		if len(lines) != 2 {
			t.Fatalf("%v: %d lines, want 2: %q", lang, len(lines), text)
		}
		if !strings.HasSuffix(lines[0], marker) {
			t.Fatalf("%v: cut call line %q lacks the marker %q", lang, lines[0], marker)
		}
		if strings.Contains(lines[1], marker) {
			t.Fatalf("%v: whole call line %q carries the marker", lang, lines[1])
		}
	}
}

func TestConnectionLogJSONNamesTheCutFieldsFieldsCut(t *testing.T) {
	raw := string(connectionLogRecord(t, true))
	if !strings.Contains(raw, `"fieldsCut":true`) || strings.Contains(raw, `"truncated"`) {
		t.Fatalf("record %s, want a fieldsCut key and no truncated key", raw)
	}
}
