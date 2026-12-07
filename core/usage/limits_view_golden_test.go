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

func protoSnapshot() Snapshot {
	now := time.Date(2026, 12, 7, 14, 59, 30, 0, time.Local)
	read := now.Add(-12 * time.Second)
	week := 7 * hoursPerDay * time.Hour
	fiveHours := 5 * time.Hour
	return Snapshot{
		At: now,
		Limits: []AccountLimits{
			{Vendor: "claude", Plan: "Max 20×", Status: LimitsReady, ReadAt: read, Limits: []contracts.Limit{
				{Window: contracts.LimitWeekly, UsedPercent: 49, Span: week, ResetsAt: now.Add(74 * time.Hour)},
				{Window: contracts.LimitWeekly, Scope: "Fable", UsedPercent: 0, Span: week, ResetsAt: now.Add(74 * time.Hour)},
			}},
			{Vendor: "claude", Account: "pro", Plan: "Max 20×", Status: LimitsReady, ReadAt: read, Limits: []contracts.Limit{
				{Window: contracts.LimitFiveHour, UsedPercent: 82, Span: fiveHours, ResetsAt: now.Add(114 * time.Minute)},
			}},
			{Vendor: "codex", Plan: "Pro", Status: LimitsReady, ReadAt: read, Limits: []contracts.Limit{
				{Window: contracts.LimitFiveHour, UsedPercent: 0, Span: fiveHours, ResetsAt: now.Add(3*time.Hour + 22*time.Minute)},
				{Window: contracts.LimitWeekly, UsedPercent: 100, Span: week, ResetsAt: now.Add(66 * time.Hour)},
			}},
			{Vendor: "antigravity", Plan: "AI Pro", Status: LimitsReady, ReadAt: read, Limits: []contracts.Limit{
				{Window: contracts.LimitWeekly, Scope: "Gemini 3 Pro", UsedPercent: 20, Span: week, ResetsAt: now.Add(4*time.Hour + 10*time.Minute)},
				{Window: contracts.LimitWeekly, Scope: "Claude Sonnet", UsedPercent: 40, Span: week, ResetsAt: now.Add(4*time.Hour + 10*time.Minute)},
			}},
			{Vendor: "grok", Plan: "SuperGrok", Status: LimitsReady, ReadAt: read, Tally: &LocalTally{Tokens: 412000, Turns: 38}},
		},
		NextTurn: &NextTurn{Vendor: "claude", Outcome: ChoiceKept},
	}
}

const protoGolden = `herrscher usage · limites · 4 fournisseurs · 5 comptes · lu il y a 12 s
● 5 ok · ◐ 1 à surveiller · ○ 1 épuisé · ◌ 1 sans lecture

   COMPTE / FENÊTRE              RESTANT                      REPRISE     RYTHME

✳ CLAUDE  [Max 20×]  ● ok
●  natif · hebdo                 ██████████░│░░░░░░░░   51 %  ↻ 3 j 2 h   ▲ en avance de 7 pts
●    └ Fable                     ███████████│████████  100 %  ↻ 3 j 2 h   pas entamé
◐  pro · 5 h                     ████░░░░░░░░│░░░░░░░   18 %  ↻ 1 h 54    ▼ fin vers 15:40

◎ CODEX  [Pro]  ○ 1 fenêtre épuisée
●  natif · 5 h                   ███████│████████████  100 %  ↻ 3 h 22    pas entamé
○  natif · hebdo                 ░░░░░░░░░░░░│░░░░░░░    0 %  ↻ 2 j 18 h  épuisé

▲ ANTIGRAVITY  [AI Pro]  ● ok
●  natif · Gemini 3 Pro · hebdo  ████████████████░░░│   80 %  ↻ 4 h 10    ▲ large
●    └ Claude Sonnet             ████████████░░░░░░░│   60 %  ↻ 4 h 10    ▲ large

𝕏 GROK  [SuperGrok]  ◌ quota non exposé
◌  natif · 7 j                   412 k tokens · 38 tours      sans fenêtre  compté localement

╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
prochaine reprise : Claude pro 5 h dans 1 h 54 · choix auto du prochain tour : claude/natif
barre = quota restant · │ = où tu devrais être au rythme régulier · ● >50 % · ◐ 10 à 50 % · ○ moins de 10 % · ◌ pas de lecture`

func TestGoldenLimitLinesReproducesTheProto(t *testing.T) {
	lines, err := LimitLines(protoSnapshot(), clitext.NewMessages(), i18n.French, termpaint.Palette{})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(lines, "\n"); got != protoGolden {
		t.Fatalf("golden mismatch:\n%s", got)
	}
}
