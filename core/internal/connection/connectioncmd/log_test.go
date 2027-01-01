package connectioncmd

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

func (d *desk) called(connID, path string, times int, fieldsCut bool) {
	d.t.Helper()
	call := keyproxy.Call{Method: http.MethodPost, Path: path, Connection: connID, Outcome: keyproxy.OutcomeDone, Status: http.StatusOK, Level: contracts.LevelWrite, FieldsCut: fieldsCut}
	for range times {
		if _, err := d.journal.Append(connID, call); err != nil {
			d.t.Fatal(err)
		}
	}
}

func (d *desk) lineTooLong(connID string) {
	d.t.Helper()
	file, err := os.OpenFile(filepath.Join(d.logDir, url.QueryEscape(connID)+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		d.t.Fatal(err)
	}
	_, writeErr := file.WriteString(strings.Repeat("x", 2<<20) + "\n")
	if err := errors.Join(writeErr, file.Close()); err != nil {
		d.t.Fatal(err)
	}
}

func (d *desk) groups(input command.Input) []callGroup {
	d.t.Helper()
	input.JSON = true
	text := d.mustRun(asOperator(d.t), verbLog, input)
	var groups []callGroup
	if err := json.Unmarshal([]byte(text), &groups); err != nil {
		d.t.Fatalf("grouped log is not a JSON array: %v (%q)", err, text)
	}
	return groups
}

func TestTheLogRendersTheCallsAndMarksThoseWithACutField(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		d := newDesk(t, work)
		d.language = lang
		d.called(work, "/cut", 1, true)
		d.called(work, "/whole", 1, false)
		marker := clitext.NewMessages().For(lang).Text(clitext.HostConnectionLogCut, nil)
		lines := strings.Split(d.mustRun(asOperator(t), verbLog, args(paramRef, work)), "\n")
		if len(lines) != 2 || !strings.Contains(lines[0], "/cut") || !strings.HasSuffix(lines[0], marker) || strings.Contains(lines[1], marker) {
			t.Fatalf("%v: log = %q, want the marker %q on the first call alone", lang, lines, marker)
		}
	}
}

func TestTheLogNotesTheLinesTooLongToRead(t *testing.T) {
	tests := []struct {
		lang    i18n.Language
		skipped int
		want    string
	}{
		{lang: i18n.English, skipped: 1, want: "1 line too long to read was skipped"},
		{lang: i18n.English, skipped: 2, want: "2 lines too long to read were skipped"},
		{lang: i18n.French, skipped: 1, want: "1 ligne trop longue pour être lue a été ignorée"},
		{lang: i18n.French, skipped: 2, want: "2 lignes trop longues pour être lues ont été ignorées"},
	}
	for _, tt := range tests {
		d := newDesk(t, work)
		d.language = tt.lang
		d.called(work, "/before", 1, false)
		for range tt.skipped {
			d.lineTooLong(work)
		}
		d.called(work, "/after", 1, false)
		text := d.mustRun(asOperator(t), verbLog, args(paramRef, work))
		for _, part := range []string{"/before", "/after", tt.want} {
			if !strings.Contains(text, part) {
				t.Errorf("log = %q, want %q", text, part)
			}
		}
	}
}

func TestTheGroupedLogOfOneConnectionCountsItsSkippedLines(t *testing.T) {
	d := newDesk(t, work)
	d.called(work, "/only", 1, false)
	d.lineTooLong(work)
	groups := d.groups(args(paramRef, work, paramGroup, flagOn))
	if len(groups) != 1 || groups[0].Skipped != 1 || len(groups[0].Calls) != 1 {
		t.Fatalf("groups = %+v, want one group with one call and one skipped line", groups)
	}
}

func TestTheLogNeedsTheManageRight(t *testing.T) {
	d := newDesk(t, work)
	d.declare(play, ana)
	d.lendToAna(work, contracts.LevelRead, connection.ShareOriginCommand)
	for _, input := range []command.Input{args(paramRef, work), args(paramRef, work, paramGroup, flagOn)} {
		_, err := d.run(asPerson(t, ana), verbLog, input)
		requireAccessRefused(t, err, connection.ErrLogRight)
	}
	d.mustRun(asPerson(t, ana), verbLog, args(paramRef, play))
}

func TestTheGroupedLogListsOnlyTheManagedConnections(t *testing.T) {
	d := newDesk(t, work)
	d.declare(play, ana)
	groups := d.groups(args(paramGroup, flagOn))
	if len(groups) != 2 || groups[0].Connection != play || groups[1].Connection != work {
		t.Fatalf("groups = %+v, want the two connections sorted", groups)
	}
	text := d.mustRun(asPerson(t, ana), verbLog, args(paramGroup, flagOn))
	if !strings.Contains(text, play) || strings.Contains(text, work) {
		t.Fatalf("grouped log = %q, want only %s", text, play)
	}
	if _, err := d.run(asPerson(t, bob), verbLog, args(paramGroup, flagOn)); !errors.Is(err, connection.ErrLogNone) {
		t.Fatalf("err = %v, want ErrLogNone", err)
	}
}

func TestTheGroupedLogStopsAtTheMaximumAcrossConnections(t *testing.T) {
	const busy, empty, late = "testbackend:a-busy", "testbackend:b-empty", "testbackend:c-late"
	d := newDesk(t, busy, empty, late)
	d.called(busy, "/bulk", connection.LogMaximum, false)
	d.called(late, "/late", 1, false)
	d.lineTooLong(late)
	groups := d.groups(args(paramGroup, flagOn, paramLimit, strconv.Itoa(connection.LogMaximum)))
	if len(groups) != 3 {
		t.Fatalf("%d groups, want one per connection", len(groups))
	}
	if groups[0].Truncated || len(groups[0].Calls) != connection.LogMaximum {
		t.Fatalf("the busy connection has %d calls, truncated %v, want them all", len(groups[0].Calls), groups[0].Truncated)
	}
	if groups[1].Truncated {
		t.Fatalf("a connection without any call = %+v, want it not truncated", groups[1])
	}
	if !groups[2].Truncated || len(groups[2].Calls) != 0 || groups[2].Skipped != 1 {
		t.Fatalf("a connection past the maximum = %+v, want it truncated with its skipped line counted", groups[2])
	}
}

func TestTheLogLimitIsBoundedAndNamesTheValueGiven(t *testing.T) {
	d := newDesk(t, work)
	maximum, over := strconv.Itoa(connection.LogMaximum), strconv.Itoa(connection.LogMaximum+1)
	d.mustRun(asOperator(t), verbLog, args(paramRef, work, paramLimit, maximum))
	tests := []struct {
		value string
		want  error
		names []string
	}{
		{value: "abc", want: errLimit, names: []string{"abc"}},
		{value: "0", want: errLimit, names: []string{"0"}},
		{value: "1\n2", want: errLimit},
		{value: over, want: errLimitMaximum, names: []string{over, maximum}},
	}
	for _, tt := range tests {
		_, err := d.run(asOperator(t), verbLog, args(paramRef, work, paramLimit, tt.value))
		if !errors.Is(err, tt.want) || strings.Contains(err.Error(), "\n") {
			t.Fatalf("limit %q gave %v, want %v on one line", tt.value, err, tt.want)
		}
		for _, name := range tt.names {
			if !strings.Contains(err.Error(), name) {
				t.Fatalf("limit %q gave %q, want it to name %q", tt.value, err, name)
			}
		}
	}
}

func TestTheLogShowsTheCallsOldestFirstAndSkipsRecordsOfAnotherShape(t *testing.T) {
	d := newDesk(t, work)
	d.called(work, "/first", 1, false)
	for _, foreign := range []any{[]int{1, 2}, "x", nil} {
		if _, err := d.journal.Append(work, foreign); err != nil {
			t.Fatal(err)
		}
	}
	d.called(work, "/second", 1, false)
	lines := strings.Split(d.mustRun(asOperator(t), verbLog, args(paramRef, work)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "/first") || !strings.Contains(lines[1], "/second") {
		t.Fatalf("log = %q, want exactly /first then /second", lines)
	}
	latest := d.mustRun(asOperator(t), verbLog, args(paramRef, work, paramLimit, "1"))
	if strings.Contains(latest, "/first") || !strings.Contains(latest, "/second") {
		t.Fatalf("limit 1 log = %q, want only /second", latest)
	}
}

func TestTheLogKeepsAPathOnOneLineOfPlainCharacters(t *testing.T) {
	d := newDesk(t, work)
	d.called(work, "/v1/\u202eevil\u2028x\x1b[31m\n2026-12-14 09:00 POST /v1/forged", 1, false)
	text := d.mustRun(asOperator(t), verbLog, args(paramRef, work))
	if strings.ContainsAny(text, "\u202e\u2028\x1b\n") {
		t.Fatalf("log = %q, want every control and direction character escaped", text)
	}
	if want := `/v1/\u202eevil\u2028x\x1b[31m\n2026-12-14`; !strings.Contains(text, want) {
		t.Fatalf("log = %q, want the path shown as %q", text, want)
	}
}

func TestTheLogNamesTheLevelInTheLanguageOfTheReply(t *testing.T) {
	d := newDesk(t, work)
	d.called(work, "/only", 1, false)
	for lang, want := range map[i18n.Language]string{i18n.English: "level write", i18n.French: "niveau écrire"} {
		d.language = lang
		if text := d.mustRun(asOperator(t), verbLog, args(paramRef, work)); !strings.Contains(text, want) {
			t.Errorf("log = %q, want %q", text, want)
		}
	}
}

func TestTheLogInJSONIsTheRecords(t *testing.T) {
	d := newDesk(t, work)
	d.called(work, "/only", 1, true)
	input := args(paramRef, work)
	input.JSON = true
	text := d.mustRun(asOperator(t), verbLog, input)
	var calls []keyproxy.Call
	if err := json.Unmarshal([]byte(text), &calls); err != nil {
		t.Fatalf("log = %s: %v", text, err)
	}
	if len(calls) != 1 || calls[0].Path != "/only" || !calls[0].FieldsCut {
		t.Fatalf("calls = %+v, want the one /only call with its cut mark", calls)
	}
}

func TestTheLogOfAConnectionNeverCalledSaysSo(t *testing.T) {
	text := newDesk(t, work).mustRun(asOperator(t), verbLog, args(paramRef, "testbackend:nobody"))
	if text == "" || strings.Contains(text, "/") {
		t.Fatalf("log = %q, want the no-call message", text)
	}
}
