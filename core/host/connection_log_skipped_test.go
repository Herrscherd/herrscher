package host

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connlog"
)

const (
	skippedTestConnection          = "testbackend:work"
	skippedTestFullConnection      = "testbackend:full"
	skippedTestTruncatedConnection = "testbackend:cut"
)

func appendLineTooLongToRead(t *testing.T, dir, connection string) {
	t.Helper()
	file, err := os.OpenFile(filepath.Join(dir, url.QueryEscape(connection)+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := file.WriteString(strings.Repeat("x", 2<<20) + "\n")
	if err := errors.Join(writeErr, file.Close()); err != nil {
		t.Fatal(err)
	}
}

func TestConnectionLogNotesTheLinesTooLongToReadEndToEnd(t *testing.T) {
	tests := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "english", lang: i18n.English, want: "1 line too long to read was skipped"},
		{name: "french", lang: i18n.French, want: "1 ligne trop longue pour être lue a été ignorée"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			journal, err := connlog.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			appendCall(t, journal, "/before")
			appendLineTooLongToRead(t, dir, skippedTestConnection)
			appendCall(t, journal, "/after")
			relay := &relayHub{}
			relay.attach(nil, journal)

			text, err := connectionLogRendered(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), tt.lang, relay, connectionTestState(t), connectionInput(map[string]string{connRefParam: skippedTestConnection}))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(text, "/before") || !strings.Contains(text, "/after") {
				t.Fatalf("log = %q, want both calls around the line too long", text)
			}
			if !strings.Contains(text, tt.want) {
				t.Fatalf("log = %q, want the note %q", text, tt.want)
			}
		})
	}
}

func TestGroupedConnectionLogJSONCountsTheLinesTooLongToRead(t *testing.T) {
	dir := t.TempDir()
	journal, err := connlog.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	appendCall(t, journal, "/only")
	appendLineTooLongToRead(t, dir, skippedTestConnection)
	relay := &relayHub{}
	relay.attach(nil, journal)
	input := contracts.Input{JSON: true, Args: map[string]string{connRefParam: skippedTestConnection, connGroupParam: "true"}}

	text, err := connectionLogRendered(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, connectionTestState(t), input)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, `"skipped":1`) {
		t.Fatalf("grouped log %q, want skipped 1", text)
	}
	var groups []connectionLogGroup
	if err := json.Unmarshal([]byte(text), &groups); err != nil {
		t.Fatalf("grouped log is not JSON: %v", err)
	}
	if len(groups) != 1 || groups[0].Skipped != 1 || len(groups[0].Calls) != 1 {
		t.Fatalf("groups = %+v, want one group with one call and one skipped line", groups)
	}
}

func TestGroupedConnectionLogCountsTheLinesTooLongOfATruncatedGroup(t *testing.T) {
	dir := t.TempDir()
	journal, err := connlog.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for range connectionLogMaximum {
		if _, err = journal.Append(skippedTestFullConnection, map[string]string{"verb": "call"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = journal.Append(skippedTestTruncatedConnection, map[string]string{"verb": "call"}); err != nil {
		t.Fatal(err)
	}
	appendLineTooLongToRead(t, dir, skippedTestTruncatedConnection)
	relay := &relayHub{}
	relay.attach(nil, journal)

	groups, err := readConnectionLogGroups(relay, []string{skippedTestFullConnection, skippedTestTruncatedConnection}, connectionLogMaximum)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 || !groups[1].Truncated || groups[1].Skipped != 1 {
		t.Fatalf("groups = %+v, want the truncated group to count its line too long to read", groups)
	}
}
