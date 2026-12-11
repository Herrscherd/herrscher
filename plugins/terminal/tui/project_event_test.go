package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestProjectEventRendersOneNoticeLinePerLanguage(t *testing.T) {
	notice := contracts.Notice{Code: contracts.CodeSessionProjectSet, Args: []contracts.Arg{contracts.Text("Name", "api"), contracts.Text("Project", "acme")}}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		t.Run(lang.String(), func(t *testing.T) {
			f := &fakeBackend{sessions: []contracts.SessionInfo{{Name: "api", ChannelID: "c", Backend: "claude", AutoCompactPercent: 92}}}
			m, _ := startModel(f)
			m.notices = contracts.NewRenderer().Render
			m.handleWindowSize(tea.WindowSizeMsg{Width: 120, Height: 30})
			tb := m.ensureTab("c")
			m.active = "c"
			m.localize(lang)
			before := len(tb.entries)

			m.renderInto(tb, contracts.Event{T: eventwire.EventProject, Project: "acme", Notice: &notice})

			if added := len(tb.entries) - before; added != 1 {
				t.Fatalf("project event added %d entries, want one", added)
			}
			last := tb.entries[len(tb.entries)-1]
			if last.role != roleNotice || strings.Contains(last.text, "\n") {
				t.Fatalf("last entry = %+v, want one notice line", last)
			}
			want, err := m.notices(lang, notice)
			if err != nil || last.text != want {
				t.Fatalf("notice line = %q, %v, want %q", last.text, err, want)
			}
		})
	}
}
