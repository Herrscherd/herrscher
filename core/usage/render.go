package usage

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	barWidth     = 20
	summarySep   = " · "
	percentScale = 100
	sparkCells   = "▁▂▃▄▅▆▇█"
	markerCell   = "│"
	noMarker     = -1
	fillCell     = "█"
	emptyCell    = "░"
	defaultMark  = "★"
	hoursPerDay  = 24
	kilo         = 1_000
	wholeFrom    = 100
	monthsInYear = 12
)

func windowKeys() map[contracts.LimitWindow]clitext.Key {
	return map[contracts.LimitWindow]clitext.Key{
		contracts.LimitFiveHour: clitext.QuotaWindowFiveHour,
		contracts.LimitWeekly:   clitext.QuotaWindowWeekly,
		contracts.LimitMonthly:  clitext.QuotaWindowMonthly,
	}
}

func rangeKeys() map[Range]clitext.Key {
	return map[Range]clitext.Key{
		Range24h:   clitext.SpendRange24h,
		Range7d:    clitext.SpendRange7d,
		Range30d:   clitext.SpendRange30d,
		Range90d:   clitext.SpendRange90d,
		RangeMonth: clitext.SpendRangeMonth,
	}
}

type renderer struct {
	messages *clitext.Messages
	lang     i18n.Language
	pal      termpaint.Palette
	err      error
}

func (r *renderer) text(key clitext.Key, params clitext.Params) string {
	value, err := r.messages.Text(r.lang, key, params)
	if r.err == nil {
		r.err = err
	}
	return value
}

func (r *renderer) dimRow(cells ...string) []string {
	painted := make([]string, len(cells))
	for index, cell := range cells {
		painted[index] = termpaint.Paint(r.pal.Dim, cell)
	}
	return painted
}

func vendorsOf(limits []AccountLimits) []string {
	var vendors []string
	for index := range limits {
		if !slices.Contains(vendors, limits[index].Vendor) {
			vendors = append(vendors, limits[index].Vendor)
		}
	}
	slices.SortStableFunc(vendors, func(a, b string) int {
		return cmp.Or(cmp.Compare(vendorRank(a), vendorRank(b)), cmp.Compare(a, b))
	})
	return vendors
}

func vendorRank(vendor string) int {
	if rank := slices.Index(vendorOrder(), vendor); rank >= 0 {
		return rank
	}
	return len(vendorOrder())
}

func vendorReady(limits []AccountLimits, vendor string) bool {
	return slices.ContainsFunc(limits, func(account AccountLimits) bool {
		return account.Vendor == vendor && account.Status == LimitsReady && len(account.Limits) > 0
	})
}

func accountName(account AccountLimits, text *renderer) string {
	name := termpaint.Escape(accountText(account.Account, text)).String()
	if account.Default {
		name += " " + termpaint.Paint(text.pal.Accent, defaultMark)
	}
	return name
}

func accountText(account string, text *renderer) string {
	if account == "" {
		return text.text(clitext.AccountNativeLabel, nil)
	}
	return account
}

func windowLabel(limit contracts.Limit, text *renderer) string {
	label := text.text(windowKeys()[limit.Window], nil)
	if limit.Scope == "" {
		return label
	}
	return text.text(clitext.QuotaWindowScoped, clitext.Params{clitext.ParamWindow: label, clitext.ParamScope: termpaint.Escape(capitalize(limit.Scope)).String()})
}

func capitalize(name string) string {
	first, size := utf8.DecodeRuneInString(name)
	return strings.ToUpper(string(first)) + name[size:]
}

func limitPercent(limit contracts.Limit, text *renderer) string {
	remaining := math.Round(Remaining(limit))
	label := clitext.FormatNumber(text.lang, remaining, 0) + percentSuffix
	if remaining <= 0 {
		return termpaint.Paint(text.pal.Bad, label)
	}
	return termpaint.Paint(text.pal.Strong, label)
}

// CostLines writes the total of the spend of the period, its daily sparkline in the zone
// of the display, and its cost by account and by model.
func CostLines(snapshot Snapshot, messages *clitext.Messages, lang i18n.Language, zone *time.Location, pal termpaint.Palette) ([]string, error) {
	text := &renderer{messages: messages, lang: lang, pal: pal}
	lines := append(truncatedNotice(snapshot, text), costBody(snapshot, text, zone)...)
	return lines, text.err
}

func truncatedNotice(snapshot Snapshot, text *renderer) []string {
	if !snapshot.LedgerTruncated {
		return nil
	}
	return []string{termpaint.Paint(text.pal.Bad, text.text(clitext.SpendLedgerTruncated, nil))}
}

func emptyLine(snapshot Snapshot, empty clitext.Key, text *renderer) string {
	key := empty
	if snapshot.LedgerTruncated {
		key = clitext.SpendUnreadable
	}
	return termpaint.Paint(text.pal.Dim, text.text(key, nil))
}

func costBody(snapshot Snapshot, text *renderer, zone *time.Location) []string {
	lang, pal := text.lang, text.pal
	spend := snapshot.Spend
	if spend.Sessions == 0 {
		return append([]string{emptyLine(snapshot, clitext.SpendEmpty, text)}, costNotes(snapshot, text)...)
	}
	sessions := text.text(clitext.SpendSessions, clitext.Params{clitext.ParamCount: spend.Sessions})
	summary := sessions + summarySep + text.text(rangeKeys()[snapshot.Range], nil) + summarySep + text.text(clitext.SpendEstimate, nil)
	lines := []string{termpaint.Paint(pal.Strong, formatMoney(lang, spend.Cost)) + "  " + termpaint.Paint(pal.Dim, summary)}
	if spark := sparkline(snapshot, text, zone); spark != "" {
		lines = append(lines, spark)
	}
	lines = append(lines, "")
	lines = append(lines, accountTable(spend.Accounts, spend.Cost, text)...)
	lines = append(lines, "")
	lines = append(lines, modelTable(spend.Models, spend.Cost, text, clitext.SpendColCost, func(share Share) string {
		return formatMoney(lang, share.Cost)
	}, func(share Share) float64 { return share.Cost })...)
	if rows := sessionCostTable(spend.Rows, text); len(rows) > 0 {
		lines = append(lines, "")
		lines = append(lines, rows...)
	}
	if detail := costDetail(spend, text); len(detail) > 0 {
		lines = append(lines, "")
		lines = append(lines, detail...)
	}
	return append(lines, costNotes(snapshot, text)...)
}

func costDetail(spend Spend, text *renderer) []string {
	rows := &termpaint.Table{}
	if spend.Split.Total() > 0 {
		rows.Add(termpaint.Paint(text.pal.Dim, text.text(clitext.SpendByType, nil)), text.text(clitext.SpendTypeSplit, clitext.Params{
			clitext.ParamIn:     formatMoneyShort(text.lang, spend.Split.In),
			clitext.ParamRead:   formatMoneyShort(text.lang, spend.Split.CacheRead),
			clitext.ParamCreate: formatMoneyShort(text.lang, spend.Split.CacheWrite),
			clitext.ParamOut:    formatMoneyShort(text.lang, spend.Split.Out),
		}))
	}
	if spend.Tokens.CacheRead > 0 {
		rows.Add(termpaint.Paint(text.pal.Dim, text.text(clitext.SpendCacheTitle, nil)), text.text(clitext.SpendCacheSaved, clitext.Params{
			clitext.ParamRead:  formatTokens(text.lang, spend.Tokens.CacheRead, text),
			clitext.ParamSaved: formatMoneyShort(text.lang, spend.Saved),
		}))
	}
	return rows.Lines()
}

// CostNotes writes what the totals of the snapshot still miss: transcripts not read yet,
// a price list not loaded yet, and the models no price is known for.
func CostNotes(snapshot Snapshot, messages *clitext.Messages, lang i18n.Language, pal termpaint.Palette) ([]string, error) {
	text := &renderer{messages: messages, lang: lang, pal: pal}
	return costNotes(snapshot, text), text.err
}

func costNotes(snapshot Snapshot, text *renderer) []string {
	var notes []string
	note := func(key clitext.Key, params clitext.Params) {
		notes = append(notes, termpaint.Paint(text.pal.Warn, "! ")+termpaint.Paint(text.pal.Dim, text.text(key, params)))
	}
	if snapshot.TranscriptsPending {
		note(clitext.SpendTranscriptsPending, nil)
	}
	if snapshot.Unreadable > 0 {
		note(clitext.SpendTranscriptsUnreadable, clitext.Params{clitext.ParamCount: snapshot.Unreadable})
	}
	if snapshot.PricesMissing {
		note(clitext.SpendPricesMissing, nil)
	}
	if len(snapshot.Spend.Unpriced) > 0 {
		note(clitext.SpendUnpriced, clitext.Params{clitext.ParamModels: clitext.Enumeration(snapshot.Spend.Unpriced)})
	}
	if len(notes) == 0 {
		return nil
	}
	return append([]string{""}, notes...)
}

func sparkline(snapshot Snapshot, text *renderer, zone *time.Location) string {
	var peak float64
	var peakAt time.Time
	for _, bucket := range snapshot.Spend.Buckets {
		if bucket.Cost > peak {
			peak, peakAt = bucket.Cost, bucket.Start
		}
	}
	if peak == 0 {
		return ""
	}
	runes := []rune(sparkCells)
	var cells strings.Builder
	for _, bucket := range snapshot.Spend.Buckets {
		index := int(math.Round(bucket.Cost / peak * float64(len(runes)-1)))
		cells.WriteRune(runes[index])
	}
	day := peakAt.In(zone).Format("15:04")
	if snapshot.Range != Range24h {
		day = text.dayLabel(peakAt.In(zone))
	}
	peakText := text.text(clitext.SpendPeak, clitext.Params{clitext.ParamCost: formatMoney(text.lang, peak), clitext.ParamDay: day})
	return termpaint.Paint(text.pal.Accent, cells.String()) + "  " + termpaint.Paint(text.pal.Dim, peakText)
}

func (r *renderer) dayLabel(day time.Time) string {
	months := strings.Split(r.text(clitext.SpendMonths, nil), ",")
	if len(months) != monthsInYear {
		return day.Format("02/01")
	}
	return r.text(clitext.SpendPeakDay, clitext.Params{clitext.ParamDay: day.Day(), clitext.ParamMonth: months[day.Month()-1]})
}

func shareOf(value, total float64) float64 {
	if total <= 0 {
		return 0
	}
	return value / total * percentScale
}

func accountTable(shares []Share, total float64, text *renderer) []string {
	rows := &termpaint.Table{Right: map[int]bool{1: true, 2: true, 3: true}}
	rows.Add(text.dimRow(text.text(clitext.SpendColAccount, nil), text.text(clitext.SpendColCost, nil), text.text(clitext.SpendColShare, nil), text.text(clitext.SpendColVolume, nil))...)
	for index := range shares {
		share := shares[index]
		rows.Add("  "+termpaint.Paint(text.pal.Accent, "●")+" "+accountLabel(share, text).String(), formatMoney(text.lang, share.Cost), formatPercent(text.lang, shareOf(share.Cost, total)), formatTokens(text.lang, share.Tokens, text))
	}
	return rows.Lines()
}

func modelTable(shares []Share, total float64, text *renderer, valueHeader clitext.Key, amount func(Share) string, value func(Share) float64) []string {
	rows := &termpaint.Table{Right: map[int]bool{1: true, 3: true}}
	rows.Add(text.dimRow(text.text(clitext.SpendColModel, nil), text.text(valueHeader, nil), "", text.text(clitext.SpendColShare, nil))...)
	var largest float64
	for index := range shares {
		largest = max(largest, value(shares[index]))
	}
	for index := range shares {
		share := shares[index]
		part := shareOf(value(share), total)
		rows.Add("  "+modelLabel(share, text).String(), amount(share), shareBar(shareOf(value(share), largest), text.pal), formatPercent(text.lang, part))
	}
	return rows.Lines()
}

func shareBar(part float64, pal termpaint.Palette) string {
	if part <= 0 {
		return strings.Repeat(" ", barWidth)
	}
	filled := min(max(int(math.Round(part/percentScale*barWidth)), 1), barWidth)
	return termpaint.Paint(pal.Fill, strings.Repeat(fillCell, filled)) + strings.Repeat(" ", barWidth-filled)
}

func accountLabel(share Share, text *renderer) termpaint.Printed {
	return termpaint.Escape(share.Vendor + summarySep + accountText(share.Account, text))
}

func modelLabel(share Share, text *renderer) termpaint.Printed {
	if share.Model == "" {
		return termpaint.Escape(text.text(clitext.SpendModelUnknown, nil))
	}
	return termpaint.Escape(share.Model)
}
