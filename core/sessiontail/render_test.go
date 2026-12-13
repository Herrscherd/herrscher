package sessiontail

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

func renderOne(t *testing.T, line Line, lang i18n.Language) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Render(&buf, line, lang, termpaint.Palette{}); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestRenderWritesClockLabelAndTextInFrench(t *testing.T) {
	const ts = "2026-12-01T10:00:05Z"
	line := Line{Session: "revue", Kind: KindHuman, Ts: ts, Text: "bonjour"}

	got := renderOne(t, line, i18n.French)
	when, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		t.Fatal(err)
	}
	want := when.Local().Format(time.TimeOnly) + "  " + "humain     " + "  bonjour\n"
	if got != want {
		t.Fatalf("Render = %q; want %q", got, want)
	}
}

func TestRenderUsesEnglishLabels(t *testing.T) {
	got := renderOne(t, Line{Kind: KindDone, Ts: "2026-12-01T10:00:05Z", Text: "ok"}, i18n.English)
	if !strings.Contains(got, "done") || !strings.HasSuffix(got, "  ok\n") {
		t.Fatalf("Render = %q; want the English done label then the text", got)
	}
}

func TestRenderShowsAnUnreadableClock(t *testing.T) {
	got := renderOne(t, Line{Kind: KindStatus, Ts: "pas une date", Text: "lecture"}, i18n.English)
	if !strings.HasPrefix(got, unknownClock+"  ") {
		t.Fatalf("Render = %q; want the unknown clock first", got)
	}
}

func TestRenderIndentsAMultiLineTextUnderItsColumn(t *testing.T) {
	got := renderOne(t, Line{Kind: KindDone, Ts: "2026-12-01T10:00:05Z", Text: "premier\nsecond\n"}, i18n.English)
	rows := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(rows) != 2 {
		t.Fatalf("want 2 rows, got %q", got)
	}
	indent := strings.Repeat(" ", columnWidth)
	if !strings.HasPrefix(rows[1], indent) || strings.TrimLeft(rows[1], " ") != "second" {
		t.Fatalf("second row %q is not indented under the text column", rows[1])
	}
}

func TestRenderTrimsTrailingSpacesOfAnEmptyText(t *testing.T) {
	got := renderOne(t, Line{Kind: KindPaused, Ts: "2026-12-01T10:00:05Z"}, i18n.English)
	if strings.HasSuffix(got, " \n") {
		t.Fatalf("Render = %q keeps trailing spaces", got)
	}
}

func TestRenderWithTheZeroPaletteWritesNoEscape(t *testing.T) {
	for _, kind := range []Kind{KindHuman, KindText, KindStatus, KindPaused, KindAbandoned, KindDone} {
		if got := renderOne(t, Line{Kind: kind, Ts: "2026-12-01T10:00:05Z", Text: "x"}, i18n.English); strings.Contains(got, "\x1b") {
			t.Fatalf("kind %s wrote an escape with the zero palette: %q", kind, got)
		}
	}
}
