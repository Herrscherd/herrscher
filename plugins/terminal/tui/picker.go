package tui

import (
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

func (m *model) openResume() {
	rows := append([]contracts.SessionInfo(nil), m.tm.Sessions()...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].LastTs > rows[j].LastTs })
	m.resumeAll = rows
	m.resumeQuery = ""
	m.applyResumeFilter()
	m.resumeOpen = true
}

func sessionSearchText(info contracts.SessionInfo) string {
	return strings.Join(append([]string{info.Name, info.Project, info.Backend}, info.Gateways...), " ")
}

func (m *model) applyResumeFilter() {
	m.resumeRows = fuzzyFilter(m.resumeAll, m.resumeQuery, sessionSearchText)
	m.resumeIdx = 0
	m.loadResumePreview()
}

func (m *model) typeResume(text string) {
	m.resumeQuery += text
	m.applyResumeFilter()
}

func (m *model) eraseResume() {
	runes := []rune(m.resumeQuery)
	if len(runes) == 0 {
		return
	}
	m.resumeQuery = string(runes[:len(runes)-1])
	m.applyResumeFilter()
}

func (m *model) loadResumePreview() {
	m.resumePreviewLines = nil
	if m.tm == nil || m.resumeIdx < 0 || m.resumeIdx >= len(m.resumeRows) {
		return
	}
	lines, err := m.tm.Scrollback(m.resumeRows[m.resumeIdx].Name)
	if err != nil {
		m.resumePreviewLines = []string{m.tr.t("tui.session.history_failed", map[string]any{tplArgReason: localizedReason(m.tr, err)})}
		return
	}
	texts := make([]string, 0, len(lines))
	for _, line := range lines {
		if text := scrollbackLineText(m.tr, line); text != "" {
			texts = append(texts, text)
		}
	}
	for _, text := range tailLines(texts, resumePreviewLines) {
		m.resumePreviewLines = append(m.resumePreviewLines, termpaint.Escape(strings.ReplaceAll(text, "\n", " ")).String())
	}
}

func (m *model) resumePreview(width int) string {
	rendered := make([]string, 0, len(m.resumePreviewLines))
	for _, text := range m.resumePreviewLines {
		rendered = append(rendered, m.st.dim.Render(truncate("  "+text, width)))
	}
	return strings.Join(rendered, "\n")
}

func (m *model) clampResume() {
	count := len(m.resumeRows)
	if m.resumeIdx >= count {
		m.resumeIdx = count - 1
	}
	if m.resumeIdx < 0 {
		m.resumeIdx = 0
	}
}

func (m *model) moveResume(d int) {
	m.resumeIdx += d
	m.clampResume()
	m.loadResumePreview()
}

func (m *model) chooseResume() tea.Cmd {
	if m.resumeIdx < 0 || m.resumeIdx >= len(m.resumeRows) {
		return nil
	}
	return m.openChannel(m.resumeRows[m.resumeIdx])
}

func (m *model) openChannel(session contracts.SessionInfo) tea.Cmd {
	if m.tm != nil {
		m.tm.Seen(session.Name)
	}
	m.releaseHeld(session.Name)
	m.ensureSessionTab(session)
	m.activate(session.ChannelID)
	if !session.Archived {
		return nil
	}
	sessionName, channel, manager := session.Name, session.ChannelID, m.tm
	return func() tea.Msg {
		out, err := manager.Resume(sessionName)
		return dispatchResultMsg{origin: channel, out: out, err: err}
	}
}

func (m *model) resumeView() string {
	if len(m.resumeRows) == 0 {
		return m.st.dim.Render("  (" + m.tr.t("tui.picker.empty", nil) + ")")
	}
	start, end := paletteWindow(len(m.resumeRows), m.resumeIdx, m.overlayRows())
	rows := make([]overlayRow, 0, end-start)
	for i := start; i < end; i++ {
		row := m.resumeRows[i]
		mark := "  "
		if row.Resumable {
			mark = "⟲ "
		}
		rows = append(rows, overlayRow{mark: mark, label: termpaint.Escape(row.Name).String(), detail: m.resumeDetail(row)})
	}
	footer := m.listFooter(ctxResume, m.tr.t("tui.common.open", nil))
	if hidden := len(m.resumeRows) - (end - start); hidden > 0 {
		footer = m.tr.t("tui.picker.more", map[string]any{tplArgCount: hidden}) + " · " + footer
	}
	if m.resumeQuery != "" {
		footer = m.tr.t("tui.picker.filtered", map[string]any{"Query": m.resumeQuery, "Footer": footer})
	}
	list := floatingList(rows, m.resumeIdx-start, footer, m.overlayWidth(), m.st)
	if preview := m.resumePreview(m.innerWidth()); preview != "" {
		list += "\n" + preview
	}
	return list
}

func (m *model) resumeDetail(row contracts.SessionInfo) string {
	state := m.tr.t("tui.picker.state_live", nil)
	if row.Archived {
		state = m.tr.t("tui.picker.state_archived", nil)
	}
	cols := []string{}
	if row.Project != "" {
		cols = append(cols, termpaint.Escape(row.Project).String())
	}
	if row.LastTs != "" {
		cols = append(cols, termpaint.Escape(row.LastTs).String())
	}
	if row.Backend != "" {
		cols = append(cols, termpaint.Escape(row.Backend).String())
	}
	if pullRequest := m.pullRequestText(row.PullRequest); pullRequest != "" {
		cols = append(cols, termpaint.Escape(pullRequest).String())
	}
	cols = append(cols, state)
	return strings.Join(cols, " · ")
}

func (m *model) openSwitch() {
	rows := append([]contracts.SessionInfo(nil), m.tm.Sessions()...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].LastTs > rows[j].LastTs })
	m.switchRows = rows
	m.switchIdx = 0
	m.switchOpen = true
}

func (m *model) clampSwitch() {
	count := len(m.switchRows)
	if m.switchIdx >= count {
		m.switchIdx = count - 1
	}
	if m.switchIdx < 0 {
		m.switchIdx = 0
	}
}

func (m *model) moveSwitch(d int) { m.switchIdx += d; m.clampSwitch() }

func (m *model) chooseSwitch() {
	if m.switchIdx < 0 || m.switchIdx >= len(m.switchRows) {
		return
	}
	row := m.switchRows[m.switchIdx]
	m.releaseHeld(row.Name)
	m.ensureSessionTab(row)
	m.activate(row.ChannelID)
}

func (m *model) switchView() string {
	if len(m.switchRows) == 0 {
		return m.st.dim.Render("  (" + m.tr.t("tui.picker.empty", nil) + ")")
	}
	start, end := paletteWindow(len(m.switchRows), m.switchIdx, m.overlayRows())
	rows := make([]overlayRow, 0, end-start)
	for i := start; i < end; i++ {
		row := m.switchRows[i]
		mark := "  "
		if tb := m.tabs[row.ChannelID]; tb != nil && tb.unread {
			mark = m.st.glyphs.unread + " "
		}
		rows = append(rows, overlayRow{mark: mark, label: termpaint.Escape(row.Name).String(), detail: termpaint.Escape(row.Project).String()})
	}
	footer := m.listFooter(ctxSessions, m.tr.t("tui.common.switch", nil))
	if hidden := len(m.switchRows) - (end - start); hidden > 0 {
		footer = m.tr.t("tui.picker.more", map[string]any{tplArgCount: hidden}) + " · " + footer
	}
	return floatingList(rows, m.switchIdx-start, footer, m.overlayWidth(), m.st)
}

func (m *model) listFooter(context keyContext, accept string) string {
	return joinNonEmpty(
		m.pairHint(actSelectPrevious, actSelectNext, m.tr.t("tui.common.choose", nil), context),
		m.pairHint(actSelectPageUp, actSelectPageDown, m.tr.t("tui.common.page", nil), context),
		m.labelledHint(actSelectAccept, accept, context),
		m.labelledHint(actSelectCancel, m.tr.t("tui.common.cancel", nil), context),
	)
}
