package usage

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	limitPercentColumn = 3
	halfPercent        = 0.5
	readyAbove         = 50
	watchFrom          = 10
	aheadWide          = 20
	aheadNoted         = 1
	ruleCell           = "╌"
	stateGap           = "  "
	branchCell         = "└ "
	clockLayout        = "15:04"
	weekdaysInWeek     = 7
	legendMarkerCell   = "▏"
)

type rowClass int

const (
	classReady rowClass = iota + 1
	classWatch
	classSpent
	classIdle
	classFailed
)

func summaryOrder() []rowClass {
	return []rowClass{classReady, classWatch, classSpent, classIdle, classFailed}
}

type tone uint32

const (
	toneGood   tone = 0x7bc86c
	toneWarn   tone = 0xe5b454
	toneBad    tone = 0xe5645a
	toneDim    tone = 0x6f6f6f
	toneText   tone = 0xd6d6d6
	toneTrack  tone = 0x2a2a2a
	greenShift      = 8
	redShift        = 16
	byteMask        = 0xff
)

func (t tone) paint(pal termpaint.Palette, bold bool) termpaint.Style {
	return pal.Tint(int(t>>redShift)&byteMask, int(t>>greenShift)&byteMask, int(t)&byteMask, bold)
}

type vendorLook struct {
	glyph string
	tone  tone
}

func vendorOrder() []string {
	kinds := declaration.Kinds(hasLook)
	slices.SortStableFunc(kinds, func(a, b string) int {
		return cmp.Compare(usageOf(a).Order, usageOf(b).Order)
	})
	return kinds
}

func hasLook(decl *backend.Declaration) bool {
	return decl.Usage.Name != ""
}

func usageOf(vendor string) backend.UsageDeclaration {
	decl, ok := declaration.Of(vendor)
	if !ok {
		return backend.UsageDeclaration{}
	}
	return decl.Usage
}

func vendorLookOf(vendor string) (vendorLook, bool) {
	declared := usageOf(vendor)
	return vendorLook{glyph: declared.Glyph, tone: tone(declared.Tone)}, declared.Name != ""
}

func limitsPalette(pal termpaint.Palette) termpaint.Palette {
	if pal.Tint == nil {
		return pal
	}
	pal.Good = toneGood.paint(pal, false)
	pal.Warn = toneWarn.paint(pal, false)
	pal.Bad = toneBad.paint(pal, false)
	pal.Dim = toneDim.paint(pal, false)
	pal.Strong = toneText.paint(pal, true)
	pal.Marker = toneText.paint(pal, false)
	pal.Track = toneTrack.paint(pal, false)
	return pal
}

func vendorGlyph(vendor string) string {
	if look, known := vendorLookOf(vendor); known {
		return look.glyph
	}
	return "●"
}

func sizedBar(limit contracts.Limit, pace Pace, fill termpaint.Style, pal termpaint.Palette, width int) string {
	filled := int(math.Round(Remaining(limit) / percentScale * float64(width)))
	marker := noMarker
	if !limit.ResetsAt.IsZero() && limit.Span > 0 {
		marker = int(math.Round((percentScale - pace.Elapsed) / percentScale * float64(width)))
	}
	trackStyle, trackCell := pal.Dim, emptyCell
	if pal.Track != nil {
		trackStyle, trackCell = pal.Track, fillCell
	}
	var cells strings.Builder
	run := func(count int, cell string, style termpaint.Style) {
		cells.WriteString(termpaint.Paint(style, strings.Repeat(cell, max(count, 0))))
	}
	fillRun := func(from, until int) {
		run(min(until, filled)-from, fillCell, fill)
		run(until-max(from, filled), trackCell, trackStyle)
	}
	if marker < 0 || marker > width {
		fillRun(0, width)
		return cells.String()
	}
	marker = min(marker, width-1)
	fillRun(0, marker)
	cells.WriteString(termpaint.Paint(pal.Marker, markerCell))
	fillRun(marker+1, width)
	return cells.String()
}

func resetLabel(limit contracts.Limit, now time.Time, text *renderer) string {
	if limit.ResetsAt.IsZero() {
		return termpaint.Paint(text.pal.Dim, text.text(clitext.QuotaResetUnknown, nil))
	}
	left := ResetIn(limit, now)
	if left == 0 {
		return text.text(clitext.QuotaResetImminent, nil)
	}
	return text.text(clitext.QuotaInDuration, clitext.Params{clitext.ParamWhen: durationText(left, text)})
}

func durationText(left time.Duration, text *renderer) string {
	if left >= hoursPerDay*time.Hour {
		days := int(left / (hoursPerDay * time.Hour))
		hours := int(left % (hoursPerDay * time.Hour) / time.Hour)
		return text.text(clitext.HealthSpanDays, clitext.Params{clitext.ParamDays: days, clitext.ParamHours: hours})
	}
	if left >= time.Hour {
		hours := int(left / time.Hour)
		minutes := int(left % time.Hour / time.Minute)
		return text.text(clitext.QuotaResetHours, clitext.Params{clitext.ParamHours: hours, clitext.ParamMinutes: fmt.Sprintf("%02d", minutes)})
	}
	return text.text(clitext.HealthSpanMinutes, clitext.Params{clitext.ParamMinutes: int((left + time.Minute - 1) / time.Minute)})
}

func (r *renderer) vendorStyle(vendor string, bold bool) termpaint.Style {
	look, known := vendorLookOf(vendor)
	if !known || r.pal.Tint == nil {
		return r.pal.Accent
	}
	return look.tone.paint(r.pal, bold)
}

func (r *renderer) fillStyle(vendor string, class rowClass) termpaint.Style {
	switch class {
	case classWatch:
		return r.pal.Warn
	case classSpent:
		return r.pal.Bad
	case classReady, classIdle, classFailed:
		return r.vendorStyle(vendor, false)
	}
	return r.vendorStyle(vendor, false)
}

func (r *renderer) percentStyle(class rowClass) termpaint.Style {
	switch class {
	case classWatch:
		return r.pal.Warn
	case classSpent:
		return r.pal.Bad
	case classReady, classIdle, classFailed:
		return r.pal.Strong
	}
	return r.pal.Strong
}

func (r *renderer) classStyle(class rowClass) termpaint.Style {
	switch class {
	case classReady:
		return r.pal.Good
	case classWatch:
		return r.pal.Warn
	case classIdle:
		return r.pal.Dim
	case classSpent, classFailed:
		return r.pal.Bad
	}
	return r.pal.Bad
}

func (c rowClass) glyph() string {
	switch c {
	case classReady:
		return "●"
	case classWatch:
		return "◐"
	case classSpent:
		return "○"
	case classFailed:
		return "✕"
	case classIdle:
		return "◌"
	}
	return "◌"
}

func (c rowClass) summaryKey() clitext.Key {
	switch c {
	case classReady:
		return clitext.HealthSummaryOK
	case classWatch:
		return clitext.QuotaSummaryWatch
	case classSpent:
		return clitext.QuotaSummaryExhausted
	case classFailed:
		return clitext.QuotaSummaryFailed
	case classIdle:
		return clitext.QuotaSummaryIdle
	}
	return clitext.QuotaSummaryIdle
}

func windowClass(limit contracts.Limit) rowClass {
	remaining := math.Round(Remaining(limit))
	switch {
	case remaining > readyAbove:
		return classReady
	case remaining >= watchFrom:
		return classWatch
	default:
		return classSpent
	}
}

func hasLimits(account AccountLimits) bool {
	return account.Status == LimitsReady && len(account.Limits) > 0
}

// LimitLines writes the banner, the window summary, the limits table and the footer of the usage view.
func LimitLines(snapshot Snapshot, messages *clitext.Messages, lang i18n.Language, pal termpaint.Palette) ([]string, error) {
	pal = limitsPalette(pal)
	text := &renderer{messages: messages, lang: lang, pal: pal}
	if len(snapshot.Limits) == 0 {
		return []string{termpaint.Paint(pal.Dim, text.text(clitext.QuotaEmpty, nil))}, text.err
	}
	table := &termpaint.Table{Right: map[int]bool{limitPercentColumn: true}}
	table.Add(text.dimRow("", text.text(clitext.QuotaColAccount, nil), text.text(clitext.QuotaColRemaining, nil), "", text.text(clitext.QuotaColReset, nil), text.text(clitext.QuotaColRhythm, nil))...)
	for _, vendor := range vendorsOf(snapshot.Limits) {
		table.Span("")
		table.Span(vendorLine(snapshot, vendor, text))
		addVendorRows(table, snapshot, vendor, text)
	}
	lines := []string{bannerLine(snapshot, text), summaryLine(snapshot.Limits, text), ""}
	lines = append(lines, table.Lines()...)
	return append(lines, footerLines(snapshot, table.Width(), text)...), text.err
}

func bannerLine(snapshot Snapshot, text *renderer) string {
	parts := []string{
		text.text(clitext.QuotaBannerLimits, nil),
		text.text(clitext.QuotaCountVendors, clitext.Params{clitext.ParamCount: len(vendorsOf(snapshot.Limits))}),
		text.text(clitext.QuotaCountAccounts, clitext.Params{clitext.ParamCount: len(snapshot.Limits)}),
	}
	if age := readAge(snapshot, text); age != "" {
		parts = append(parts, age)
	}
	return termpaint.Paint(text.pal.Strong, text.text(clitext.QuotaBannerTitle, nil)) + termpaint.Paint(text.pal.Dim, summarySep+strings.Join(parts, summarySep))
}

func readAge(snapshot Snapshot, text *renderer) string {
	oldest, found := oldestRead(snapshot.Limits)
	if !found {
		return ""
	}
	age := snapshot.At.Sub(oldest)
	switch {
	case age < time.Second:
		return text.text(clitext.QuotaBannerNow, nil)
	case age < time.Minute:
		return text.text(clitext.QuotaBannerAge, clitext.Params{clitext.ParamAge: text.text(clitext.QuotaAgeSeconds, clitext.Params{clitext.ParamCount: int(age / time.Second)})})
	case age < time.Hour:
		return text.text(clitext.QuotaBannerAge, clitext.Params{clitext.ParamAge: text.text(clitext.QuotaAgeMinutes, clitext.Params{clitext.ParamCount: int(age / time.Minute)})})
	default:
		return text.text(clitext.QuotaBannerAge, clitext.Params{clitext.ParamAge: text.text(clitext.QuotaAgeHours, clitext.Params{clitext.ParamCount: int(age / time.Hour)})})
	}
}

func oldestRead(limits []AccountLimits) (time.Time, bool) {
	var oldest time.Time
	for index := range limits {
		readAt := limits[index].ReadAt
		if readAt.IsZero() {
			continue
		}
		if oldest.IsZero() || readAt.Before(oldest) {
			oldest = readAt
		}
	}
	return oldest, !oldest.IsZero()
}

func summaryLine(limits []AccountLimits, text *renderer) string {
	counts := classCounts(limits)
	var parts []string
	for _, class := range summaryOrder() {
		if counts[class] == 0 {
			continue
		}
		label := class.glyph() + " " + text.text(class.summaryKey(), clitext.Params{clitext.ParamCount: counts[class]})
		parts = append(parts, termpaint.Paint(text.classStyle(class), label))
	}
	return strings.Join(parts, termpaint.Paint(text.pal.Dim, summarySep))
}

func classCounts(limits []AccountLimits) map[rowClass]int {
	counts := make(map[rowClass]int)
	for index := range limits {
		account := limits[index]
		switch {
		case account.Status == LimitsFailed:
			counts[classFailed]++
		case !hasLimits(account):
			counts[classIdle]++
		default:
			for _, limit := range account.Limits {
				counts[windowClass(limit)]++
			}
		}
	}
	return counts
}

func vendorLine(snapshot Snapshot, vendor string, text *renderer) string {
	line := termpaint.Paint(text.vendorStyle(vendor, false), vendorGlyph(vendor)) + " " + termpaint.Paint(text.vendorStyle(vendor, true), termpaint.Escape(strings.ToUpper(vendor)).String())
	if chip := planChip(snapshot.Limits, vendor); chip != "" {
		line += stateGap + termpaint.Tag(text.pal.Chip, termpaint.Escape(chip).String())
	}
	return line + stateGap + vendorState(snapshot.Limits, vendor, text)
}

func planChip(limits []AccountLimits, vendor string) string {
	var plans []string
	for index := range limits {
		account := limits[index]
		if account.Vendor != vendor || account.Plan == "" || slices.Contains(plans, account.Plan) {
			continue
		}
		if slices.ContainsFunc(limits, func(other AccountLimits) bool {
			return other.Vendor == vendor && other.Account == account.Plan
		}) {
			continue
		}
		plans = append(plans, account.Plan)
	}
	return strings.Join(plans, summarySep)
}

func vendorState(limits []AccountLimits, vendor string, text *renderer) string {
	var failed, unexposed bool
	spent := 0
	for index := range limits {
		account := limits[index]
		if account.Vendor != vendor {
			continue
		}
		failed = failed || account.Status == LimitsFailed
		unexposed = unexposed || (account.Status == LimitsReady && len(account.Limits) == 0)
		spent += countSpent(account.Limits)
	}
	readable := vendorReady(limits, vendor)
	switch {
	case failed:
		return termpaint.Paint(text.pal.Bad, classFailed.glyph()+" "+text.text(clitext.QuotaReadFailed, nil))
	case spent > 0:
		return termpaint.Paint(text.pal.Bad, classSpent.glyph()+" "+text.text(clitext.QuotaVendorWindowsExhausted, clitext.Params{clitext.ParamCount: spent}))
	case !readable && unexposed:
		return termpaint.Paint(text.pal.Dim, classIdle.glyph()+" "+text.text(clitext.QuotaStateNotExposed, nil))
	case !readable:
		return termpaint.Paint(text.pal.Dim, classIdle.glyph()+" "+text.text(clitext.QuotaStateUnavailable, nil))
	}
	return termpaint.Paint(text.pal.Good, classReady.glyph()+" "+text.text(clitext.QuotaVendorOK, nil))
}

func countSpent(limits []contracts.Limit) int {
	spent := 0
	for _, limit := range limits {
		if Remaining(limit) <= 0 {
			spent++
		}
	}
	return spent
}

func addVendorRows(table *termpaint.Table, snapshot Snapshot, vendor string, text *renderer) {
	for index := range snapshot.Limits {
		account := snapshot.Limits[index]
		if account.Vendor != vendor {
			continue
		}
		switch {
		case account.Status == LimitsFailed:
			table.Spill(termpaint.Paint(text.pal.Bad, classFailed.glyph()), escapedAccount(account, text), termpaint.Paint(text.pal.Bad, text.text(clitext.QuotaReadFailed, nil)))
		case hasLimits(account):
			for limitIndex := range account.Limits {
				table.Add(accountLimitCells(snapshot, account, limitIndex, text)...)
			}
		default:
			addLocalRow(table, account, text)
		}
	}
}

func addLocalRow(table *termpaint.Table, account AccountLimits, text *renderer) {
	var tally LocalTally
	if account.Tally != nil {
		tally = *account.Tally
	}
	label := escapedAccount(account, text) + summarySep + text.text(clitext.QuotaWindowTally, nil)
	counted := text.text(clitext.QuotaTallyVolume, clitext.Params{clitext.ParamTokens: formatTokens(text.lang, tally.Tokens, text)}) + summarySep + text.text(clitext.QuotaTallyTurns, clitext.Params{clitext.ParamCount: tally.Turns})
	table.Spill(
		termpaint.Paint(text.pal.Dim, classIdle.glyph()),
		termpaint.Paint(text.pal.Dim, label),
		termpaint.Paint(text.pal.Dim, counted),
		"",
		termpaint.Paint(text.pal.Dim, text.text(clitext.QuotaTallyNoWindow, nil)),
		termpaint.Paint(text.pal.Dim, text.text(clitext.QuotaTallyLocal, nil)),
	)
}

func accountLimitCells(snapshot Snapshot, account AccountLimits, index int, text *renderer) []string {
	limit := account.Limits[index]
	class := windowClass(limit)
	return []string{
		termpaint.Paint(text.classStyle(class), class.glyph()),
		limitLabel(account, index, text),
		sizedBar(limit, PaceOf(limit, snapshot.At), text.fillStyle(account.Vendor, class), text.pal, barWidth),
		termpaint.Paint(text.percentStyle(class), clitext.FormatNumber(text.lang, math.Round(Remaining(limit)), 0)+percentSuffix),
		resetCell(limit, snapshot.At, text),
		rhythmCell(snapshot, account, index, text),
	}
}

func escapedAccount(account AccountLimits, text *renderer) string {
	return termpaint.Escape(accountText(account.Account, text)).String()
}

func limitLabel(account AccountLimits, index int, text *renderer) string {
	limit := account.Limits[index]
	window := text.text(windowKeys()[limit.Window], nil)
	name := escapedAccount(account, text)
	if limit.Scope == "" {
		return name + summarySep + window
	}
	scope := termpaint.Escape(capitalize(limit.Scope)).String()
	if index == 0 && singleWindow(account.Limits) {
		return name + summarySep + scope
	}
	if index == 0 {
		return name + summarySep + scope + summarySep + window
	}
	if account.Limits[index-1].Window == limit.Window {
		return termpaint.Paint(text.pal.Dim, stateGap+branchCell+scope)
	}
	return termpaint.Paint(text.pal.Dim, stateGap+branchCell+scope+summarySep+window)
}

func singleWindow(limits []contracts.Limit) bool {
	return !slices.ContainsFunc(limits, func(limit contracts.Limit) bool {
		return limit.Window != limits[0].Window
	})
}

func resetCell(limit contracts.Limit, now time.Time, text *renderer) string {
	if limit.ResetsAt.IsZero() {
		return termpaint.Paint(text.pal.Dim, text.text(clitext.QuotaResetLabel, clitext.Params{clitext.ParamWhen: text.text(clitext.QuotaResetUnknownMark, nil)}))
	}
	left := ResetIn(limit, now)
	if left == 0 {
		return text.text(clitext.QuotaResetLabel, clitext.Params{clitext.ParamWhen: text.text(clitext.QuotaResetNow, nil)})
	}
	return text.text(clitext.QuotaResetLabel, clitext.Params{clitext.ParamWhen: durationText(left, text)})
}

func rhythmCell(snapshot Snapshot, account AccountLimits, index int, text *renderer) string {
	limit := account.Limits[index]
	if Remaining(limit) <= 0 {
		if name, switched := switchTarget(snapshot.Limits, account, text); switched {
			return termpaint.Paint(text.pal.Bad, text.text(clitext.QuotaRhythmSwitch, clitext.Params{clitext.ParamAccount: name}))
		}
		return termpaint.Paint(text.pal.Bad, text.text(clitext.QuotaExhausted, nil))
	}
	if limit.UsedPercent < halfPercent {
		return termpaint.Paint(text.pal.Dim, text.text(clitext.QuotaRhythmUnused, nil))
	}
	if limit.Span <= 0 || limit.ResetsAt.IsZero() {
		return ""
	}
	elapsed := PaceOf(limit, snapshot.At).Elapsed
	if limit.UsedPercent > elapsed {
		return termpaint.Paint(text.pal.Warn, endText(limit, elapsed, snapshot.At, text))
	}
	ahead := elapsed - limit.UsedPercent
	switch {
	case ahead >= aheadWide:
		return termpaint.Paint(text.pal.Good, text.text(clitext.QuotaRhythmWide, nil))
	case ahead >= aheadNoted:
		return termpaint.Paint(text.pal.Good, text.text(clitext.QuotaRhythmAhead, clitext.Params{clitext.ParamPoints: int(math.Round(ahead))}))
	default:
		return termpaint.Paint(text.pal.Dim, text.text(clitext.QuotaRhythmOnPace, nil))
	}
}

func switchTarget(limits []AccountLimits, account AccountLimits, text *renderer) (string, bool) {
	reads := vendorReads(limits, account.Vendor)
	choice := ChooseAccount(account.Name(), reads)
	if choice.Outcome != ChoiceSwitched {
		return "", false
	}
	for index := range reads {
		if reads[index].Name() == choice.To {
			return termpaint.Escape(accountText(reads[index].Account, text)).String(), true
		}
	}
	return "", false
}

func endText(limit contracts.Limit, elapsed float64, now time.Time, text *renderer) string {
	start := limit.ResetsAt.Add(-limit.Span)
	end := start.Add(time.Duration(float64(limit.Span) * elapsed / limit.UsedPercent)).In(time.Local)
	clock := end.Format(clockLayout)
	today := now.In(time.Local)
	if end.YearDay() == today.YearDay() && end.Year() == today.Year() {
		return text.text(clitext.QuotaRhythmEnd, clitext.Params{clitext.ParamTime: clock})
	}
	return text.text(clitext.QuotaRhythmEndDay, clitext.Params{clitext.ParamDay: weekdayText(end, text), clitext.ParamTime: clock})
}

func weekdayText(day time.Time, text *renderer) string {
	names := strings.Split(text.text(clitext.QuotaRhythmWeekdays, nil), ",")
	if len(names) != weekdaysInWeek {
		return day.Format(time.DateOnly)
	}
	return names[day.Weekday()]
}

func footerLines(snapshot Snapshot, width int, text *renderer) []string {
	lines := []string{"", termpaint.Paint(text.pal.Dim, strings.Repeat(ruleCell, width))}
	var segments []string
	if reset := nextResetText(snapshot, text); reset != "" {
		segments = append(segments, termpaint.Paint(text.pal.Dim, text.text(clitext.QuotaNextReset, nil))+termpaint.Paint(text.pal.Strong, reset))
	}
	if choice := nextChoiceText(snapshot, text); choice != "" {
		segments = append(segments, termpaint.Paint(text.pal.Dim, text.text(clitext.QuotaNextChoice, nil))+choice)
	}
	if len(segments) > 0 {
		lines = append(lines, strings.Join(segments, termpaint.Paint(text.pal.Dim, summarySep)))
	}
	return append(lines, legendLine(text))
}

func nextResetText(snapshot Snapshot, text *renderer) string {
	var next contracts.Limit
	var owner AccountLimits
	found := false
	for index := range snapshot.Limits {
		account := snapshot.Limits[index]
		if !hasLimits(account) {
			continue
		}
		for _, limit := range account.Limits {
			if limit.ResetsAt.IsZero() || limit.UsedPercent < halfPercent || ResetIn(limit, snapshot.At) == 0 {
				continue
			}
			if !found || ResetIn(limit, snapshot.At) < ResetIn(next, snapshot.At) {
				next, owner, found = limit, account, true
			}
		}
	}
	if !found {
		return ""
	}
	parts := []string{termpaint.Escape(capitalize(owner.Vendor)).String()}
	if owner.Account != "" {
		parts = append(parts, escapedAccount(owner, text))
	}
	parts = append(parts, windowLabel(next, text), text.text(clitext.QuotaInDuration, clitext.Params{clitext.ParamWhen: durationText(ResetIn(next, snapshot.At), text)}))
	return strings.Join(parts, " ")
}

func nextChoiceText(snapshot Snapshot, text *renderer) string {
	next := snapshot.NextTurn
	if next == nil {
		return ""
	}
	choice := termpaint.Paint(text.pal.Good, termpaint.Escape(next.Vendor).String()+"/"+termpaint.Escape(accountText(next.Account, text)).String())
	if next.Outcome == ChoiceNoQuota {
		choice += " " + termpaint.Paint(text.pal.Bad, text.text(clitext.QuotaNoQuota, nil))
	}
	return choice
}

func legendLine(text *renderer) string {
	entry := func(glyph string, style termpaint.Style, key clitext.Key) string {
		return termpaint.Paint(style, glyph) + termpaint.Paint(text.pal.Dim, " "+text.text(key, nil))
	}
	pieces := []string{
		termpaint.Paint(text.pal.Dim, text.text(clitext.QuotaLegendBar, nil)),
		entry(legendMarkerCell, text.pal.Marker, clitext.QuotaLegendMarker),
		entry(classReady.glyph(), text.pal.Good, clitext.QuotaLegendGood),
		entry(classWatch.glyph(), text.pal.Warn, clitext.QuotaLegendWatch),
		entry(classSpent.glyph(), text.pal.Bad, clitext.QuotaLegendExhausted),
		entry(classIdle.glyph(), text.pal.Dim, clitext.QuotaLegendIdle),
	}
	return strings.Join(pieces, termpaint.Paint(text.pal.Dim, summarySep))
}
