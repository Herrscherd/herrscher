package host

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
)

const nsNotice = "notice"

type noticeFamily struct {
	store    *state.State
	sessions *sessionTable
}

type noticeEntry struct {
	Session string                 `json:"session"`
	At      string                 `json:"at"`
	Notice  *contracts.Notice      `json:"notice,omitempty"`
	Summary *contracts.TurnSummary `json:"summary,omitempty"`
}

type noticeListing struct {
	entries []noticeEntry
}

func mountNoticeFamily(reg *cli.Registry, family noticeFamily) error {
	node, err := family.node()
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func (f noticeFamily) node() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsNotice), contracts.RoleMember,
		contracts.Leaf(name("list"), contracts.EffectRead, f.listRun).Role(contracts.RoleViewer),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (f noticeFamily) listRun(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	var listing noticeListing
	for _, recent := range f.sessions.notices.recentNotices() {
		if !f.visible(ctx, recent) {
			continue
		}
		listing.entries = append(listing.entries, noticeEntry{
			Session: recent.session,
			At:      recent.at.UTC().Format(time.RFC3339),
			Notice:  recent.notice,
			Summary: recent.summary,
		})
	}
	return contracts.DataResult(listing), nil
}

func (f noticeFamily) visible(ctx context.Context, entry recentNotice) bool {
	principal := authz.PrincipalFrom(ctx)
	holder := authz.HolderFrom(ctx)
	if entry.session == "" {
		return principal.Session == ""
	}
	if principal.Session != "" && !accessview.Of(f.store).InSubtree(principal.Session, entry.session) {
		return false
	}
	person := accessview.Of(f.store).Acting(principal)
	if person != "" && entry.owner == person {
		return true
	}
	return holder == authz.Human(authz.RoleOwner)
}

func (l noticeListing) MarshalJSON() ([]byte, error) {
	if l.entries == nil {
		return []byte("[]"), nil
	}
	return json.Marshal(l.entries)
}

func (l noticeListing) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	if len(l.entries) == 0 {
		return messages.For(lang).Text(clitext.NoticeListEmpty, nil), nil
	}
	rows := make([]string, 0, len(l.entries))
	translator := messages.For(lang)
	for _, entry := range l.entries {
		rows = append(rows, renderNoticeEntry(translator, lang, entry))
	}
	return strings.Join(rows, "\n"), nil
}

func renderNoticeEntry(translator *clitext.Translator, lang i18n.Language, entry noticeEntry) string {
	if entry.Summary != nil {
		return translator.Text(clitext.NoticeListTurn, clitext.Params{
			clitext.ParamWhen:        entry.At,
			clitext.ParamName:        entry.Session,
			clitext.ParamNoticeFiles: turnFilesText(translator, entry.Summary.Files),
			clitext.ParamDuration:    turnDuration(entry.Summary.DurationMs),
			clitext.ParamNoticeReady: turnReadyText(translator, entry.Summary.ReadyToPush),
		})
	}
	return translator.Text(clitext.NoticeListRow, clitext.Params{
		clitext.ParamWhen:   entry.At,
		clitext.ParamName:   entry.Session,
		clitext.ParamNotice: clitext.RenderNotice(lang, *entry.Notice),
	})
}

func turnFilesText(translator *clitext.Translator, files *int) string {
	if files == nil {
		return translator.Text(clitext.NoticeTurnFilesUnknown, nil)
	}
	return translator.Text(clitext.NoticeTurnFiles, clitext.Params{clitext.ParamCount: *files})
}

func turnReadyText(translator *clitext.Translator, ready bool) string {
	if ready {
		return translator.Text(clitext.NoticeTurnReady, nil)
	}
	return translator.Text(clitext.NoticeTurnNotReady, nil)
}

func turnDuration(millis *int64) int64 {
	if millis == nil {
		return 0
	}
	return *millis
}
