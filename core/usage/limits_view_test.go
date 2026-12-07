package usage

import (
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

func viewLines(t *testing.T, snapshot Snapshot) []string {
	t.Helper()
	lines, err := LimitLines(snapshot, clitext.NewMessages(), i18n.French, termpaint.Palette{})
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

func rowContaining(t *testing.T, lines []string, marker string) string {
	t.Helper()
	for _, line := range lines {
		if strings.Contains(line, marker) {
			return line
		}
	}
	t.Fatalf("no row contains %q:\n%s", marker, strings.Join(lines, "\n"))
	return ""
}

func viewNow() time.Time {
	return time.Date(2026, 12, 7, 23, 0, 0, 0, time.Local)
}

func weeklyLimit(now time.Time, used float64, resetIn time.Duration) contracts.Limit {
	return contracts.Limit{Window: contracts.LimitWeekly, UsedPercent: used, Span: 7 * hoursPerDay * time.Hour, ResetsAt: now.Add(resetIn)}
}

func soloSnapshot(now time.Time, limits ...contracts.Limit) Snapshot {
	return Snapshot{At: now, Limits: []AccountLimits{{Vendor: "claude", Status: LimitsReady, ReadAt: now.Add(-time.Second), Limits: limits}}}
}

func TestLimitLinesEmptySnapshotSaysSo(t *testing.T) {
	lines := viewLines(t, Snapshot{At: viewNow()})
	if len(lines) != 1 || lines[0] != "aucun compte à lire" {
		t.Fatalf("empty snapshot = %q", lines)
	}
}

func TestLimitLinesGivesEachWindowItsClassGlyph(t *testing.T) {
	now := viewNow()
	for _, tc := range []struct {
		name  string
		used  float64
		glyph string
	}{
		{"above half left is ready", 49, "●"},
		{"exactly half left is watched", 50, "◐"},
		{"ten percent left is watched", 90, "◐"},
		{"nine percent left is spent", 91, "○"},
		{"nothing left is spent", 100, "○"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := rowContaining(t, viewLines(t, soloSnapshot(now, weeklyLimit(now, tc.used, 84*time.Hour))), "natif · hebdo")
			if !strings.HasPrefix(row, tc.glyph+" ") {
				t.Fatalf("row = %q, want glyph %s", row, tc.glyph)
			}
		})
	}
}

func TestLimitLinesRhythmBranches(t *testing.T) {
	now := viewNow()
	for _, tc := range []struct {
		name  string
		limit contracts.Limit
		want  string
	}{
		{
			name:  "nothing used yet",
			limit: weeklyLimit(now, 0.4, 84*time.Hour),
			want:  "pas entamé",
		},
		{
			name:  "use exactly on pace",
			limit: weeklyLimit(now, 50, 84*time.Hour),
			want:  "au rythme",
		},
		{
			name:  "end projected the next day",
			limit: contracts.Limit{Window: contracts.LimitFiveHour, UsedPercent: 50, Span: 5 * time.Hour, ResetsAt: now.Add(165 * time.Minute)},
			want:  "▼ fin vers mar. 01:15",
		},
		{
			name:  "no span means no rhythm",
			limit: contracts.Limit{Window: contracts.LimitWeekly, UsedPercent: 30, ResetsAt: now.Add(84 * time.Hour)},
			want:  "↻ 3 j 12 h",
		},
		{
			name:  "exhausted without another account",
			limit: weeklyLimit(now, 100, 84*time.Hour),
			want:  "épuisé",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := rowContaining(t, viewLines(t, soloSnapshot(now, tc.limit)), "natif")
			if !strings.HasSuffix(strings.TrimRight(row, " "), tc.want) {
				t.Fatalf("row = %q, want it to end with %q", row, tc.want)
			}
		})
	}
}

func TestLimitLinesSwitchesAnExhaustedAccountToAReadyOne(t *testing.T) {
	now := viewNow()
	snapshot := Snapshot{At: now, Limits: []AccountLimits{
		{Vendor: "claude", Status: LimitsReady, ReadAt: now, Limits: []contracts.Limit{weeklyLimit(now, 100, 84*time.Hour)}},
		{Vendor: "claude", Account: "pro", Status: LimitsReady, ReadAt: now, Limits: []contracts.Limit{weeklyLimit(now, 10, 84*time.Hour)}},
	}}
	row := rowContaining(t, viewLines(t, snapshot), "natif · hebdo")
	if !strings.HasSuffix(strings.TrimRight(row, " "), "bascule sur pro") {
		t.Fatalf("row = %q, want the switch to pro", row)
	}
}

func TestLimitLinesChipShowsPlansThatAreNotAccountNames(t *testing.T) {
	now := viewNow()
	for _, tc := range []struct {
		name     string
		accounts []AccountLimits
		want     string
	}{
		{
			name:     "a plan is chipped",
			accounts: []AccountLimits{{Vendor: "claude", Plan: "Max 20×", Status: LimitsReady, Limits: []contracts.Limit{weeklyLimit(now, 10, time.Hour)}}},
			want:     "✳ CLAUDE  [Max 20×]  ● ok",
		},
		{
			name: "a plan named like an account is not chipped",
			accounts: []AccountLimits{
				{Vendor: "claude", Plan: "Plus", Status: LimitsReady, Limits: []contracts.Limit{weeklyLimit(now, 10, time.Hour)}},
				{Vendor: "claude", Account: "Plus", Status: LimitsReady, Limits: []contracts.Limit{weeklyLimit(now, 10, time.Hour)}},
			},
			want: "✳ CLAUDE  ● ok",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines := viewLines(t, Snapshot{At: now, Limits: tc.accounts})
			if !containsLine(lines, tc.want) {
				t.Fatalf("no line %q in\n%s", tc.want, strings.Join(lines, "\n"))
			}
		})
	}
}

func containsLine(lines []string, want string) bool {
	for _, line := range lines {
		if line == want {
			return true
		}
	}
	return false
}

func TestLimitLinesOverflowsTheTallyAndTheFailureWithoutWideningColumns(t *testing.T) {
	now := viewNow()
	snapshot := Snapshot{At: now, Limits: []AccountLimits{
		{Vendor: "grok", Plan: "SuperGrok", Status: LimitsReady, ReadAt: now, Tally: &LocalTally{Tokens: 412000, Turns: 38}},
		{Vendor: "grok", Account: "alt", Status: LimitsFailed, ReadAt: now},
	}}
	lines := viewLines(t, snapshot)
	if row := rowContaining(t, lines, "natif · 7 j"); !strings.Contains(row, "412 k tokens · 38 tours") || !strings.Contains(row, "sans fenêtre") {
		t.Fatalf("tally row = %q", row)
	}
	if row := rowContaining(t, lines, "alt"); !strings.HasPrefix(row, "✕") || !strings.HasSuffix(row, "lecture échouée") {
		t.Fatalf("failed row = %q", row)
	}
}

func TestLimitLinesSummaryOnlyWritesNonZeroParts(t *testing.T) {
	now := viewNow()
	lines := viewLines(t, soloSnapshot(now, weeklyLimit(now, 10, time.Hour)))
	if lines[1] != "● 1 ok" {
		t.Fatalf("summary = %q", lines[1])
	}
}

func TestLimitLinesFooterKeepsOnlyTheLegendWithoutAnyReset(t *testing.T) {
	now := viewNow()
	lines := viewLines(t, Snapshot{At: now, Limits: []AccountLimits{{Vendor: "grok", Status: LimitsReady, ReadAt: now}}})
	tail := lines[len(lines)-3:]
	if tail[0] != "" || !strings.HasPrefix(tail[1], "╌") || !strings.HasPrefix(tail[2], "barre = quota restant") {
		t.Fatalf("footer = %q", tail)
	}
	for _, line := range lines {
		if strings.Contains(line, "prochaine reprise") {
			t.Fatalf("footer shows a next reset without a window: %q", line)
		}
	}
}

func TestPlanChipWritesControlsAsEscapes(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	lines := viewLines(t, Snapshot{At: now, Limits: []AccountLimits{
		{Vendor: "codex", Plan: "Pro\x1b]0;title\a", Status: LimitsReady, ReadAt: now, Limits: []contracts.Limit{{Window: contracts.LimitWeekly, UsedPercent: 10}}},
	}})
	vendor := rowContaining(t, lines, "CODEX")
	if strings.ContainsAny(vendor, "\x1b\a") {
		t.Fatalf("plan chip kept raw controls: %q", vendor)
	}
}

func TestVendorScopeAndNextTurnWriteControlsAsEscapes(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	vendor := "codex\x1b]0;v\a"
	lines := viewLines(t, Snapshot{At: now, NextTurn: &NextTurn{Vendor: vendor, Outcome: ChoiceKept}, Limits: []AccountLimits{
		{Vendor: vendor, Status: LimitsReady, ReadAt: now, Limits: []contracts.Limit{
			{Window: contracts.LimitWeekly, Scope: "opus\x1b]0;s\a", UsedPercent: 10, Span: time.Hour, ResetsAt: now.Add(time.Minute)},
		}},
	}})
	for _, line := range lines {
		if strings.ContainsAny(line, "\x1b\a") {
			t.Fatalf("view kept raw controls: %q", line)
		}
	}
}
