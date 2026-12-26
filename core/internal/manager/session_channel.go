package manager

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func sessionBannerNotice(repo, name, worktree, branch, cmd, modelID string, shared bool) contracts.Notice {
	args := []contracts.Arg{contracts.Text(noticeNameParam, name)}
	if repo != "" {
		args = append(
			args,
			contracts.Text(noticeProjectParam, filepath.Base(repo)),
			contracts.Text(noticeRepoParam, " ("+fmt.Sprintf("%#q", repo)+")"),
		)
	}
	args = append(args, contracts.Text(commandParam, fmt.Sprintf("%#q", cmd)))
	code := contracts.CodeSessionBannerNotGit
	switch {
	case worktree != "":
		code = contracts.CodeSessionBannerWorktree
		args = append(args, contracts.Text(worktreePathParam, fmt.Sprintf("%#q", worktree)), contracts.Text(branchParam, fmt.Sprintf("%#q", branch)))
	case shared:
		code = contracts.CodeSessionBannerShared
	}
	if modelID != "" {
		code = withModelBanner(code)
		args = append(args, contracts.Text(modelParam, fmt.Sprintf("%#q", modelID)))
	}
	if repo == "" {
		code = withoutRepoBanner(code)
	}
	return contracts.Notice{Code: code, Args: args}
}

func withModelBanner(code contracts.Code) contracts.Code {
	if code == contracts.CodeSessionBannerWorktree {
		return contracts.CodeSessionBannerWorktreeModel
	}
	if code == contracts.CodeSessionBannerShared {
		return contracts.CodeSessionBannerSharedModel
	}
	return contracts.CodeSessionBannerNotGitModel
}

func withoutRepoBanner(code contracts.Code) contracts.Code {
	if code == contracts.CodeSessionBannerWorktree {
		return contracts.CodeSessionBannerNoRepoWorktree
	}
	if code == contracts.CodeSessionBannerWorktreeModel {
		return contracts.CodeSessionBannerNoRepoWorktreeModel
	}
	if code == contracts.CodeSessionBannerShared {
		return contracts.CodeSessionBannerNoRepoShared
	}
	if code == contracts.CodeSessionBannerSharedModel {
		return contracts.CodeSessionBannerNoRepoSharedModel
	}
	if code == contracts.CodeSessionBannerNotGitModel {
		return contracts.CodeSessionBannerNoRepoNotGitModel
	}
	return contracts.CodeSessionBannerNoRepoNotGit
}

func (h *Handler) renderNotices(lang i18n.Language, notices []contracts.Notice) string {
	lines := make([]string, 0, len(notices))
	for _, notice := range notices {
		text, err := contracts.NewRenderer().Render(lang, notice)
		if err != nil {
			h.log.Warn("session notice not rendered for the reply", "code", notice.Code, "err", err)
			continue
		}
		lines = append(lines, text)
	}
	return strings.Join(lines, "\n")
}

type channelSlot struct {
	id    string
	owned bool
	typ   string
}

func (h *Handler) openChannel(ctx context.Context, req createRequest, title string) (channelSlot, error) {
	if req.adopted != "" {
		return channelSlot{id: req.adopted, typ: "text"}, nil
	}
	if req.admin == nil {
		return channelSlot{}, h.failure(clitext.HostErrNoChannelAdmin, nil, ErrNoChannelAdmin)
	}
	return h.openUnder(ctx, req.admin, req.home, req.lang, title)
}

func (h *Handler) openUnder(ctx context.Context, admin channelAdmin, home state.HomeRef, lang, title string) (channelSlot, error) {
	switch {
	case state.KindOfHome(home.Type).OpensChannels():
		chID, err := admin.CreateUnder(ctx, home.ID, title)
		if err != nil {
			return channelSlot{}, h.causedBy(clitext.HostErrCreateChannel, clitext.Params{}, err)
		}
		return channelSlot{id: chID, owned: true, typ: "text"}, nil
	case state.KindOfHome(home.Type).PostsToForum():
		chID, err := admin.ForumPost(ctx, home.ID, title, h.textIn(h.noticeLanguage(lang), clitext.HostSessionStartedPost, clitext.Params{clitext.ParamName: title}))
		if err != nil {
			return channelSlot{}, h.causedBy(clitext.HostErrCreateForumPost, clitext.Params{}, err)
		}
		return channelSlot{id: chID, owned: true, typ: home.Type}, nil
	default:
		return channelSlot{}, &UnsupportedHomeTypeError{Type: home.Type}
	}
}

// OpenGatewaySalon opens the salon of a gateway under the given home.
func (h *Handler) OpenGatewaySalon(ctx context.Context, kind, under, title string) (string, error) {
	admin := h.gatewayAdmins[kind]
	if admin == nil {
		return "", h.failure(clitext.HostErrNoChannelAdmin, nil, ErrNoChannelAdmin)
	}
	home, err := h.inspectHome(ctx, admin, under)
	if err != nil {
		return "", err
	}
	slot, err := h.openUnder(ctx, admin, home, "", title)
	if err != nil {
		return "", err
	}
	return slot.id, nil
}

// DiscardGatewaySalon archives the salon of a gateway.
func (h *Handler) DiscardGatewaySalon(ctx context.Context, kind, channelID string) error {
	admin := h.gatewayAdmins[kind]
	if admin == nil {
		return h.failure(clitext.HostErrNoChannelAdmin, nil, ErrNoChannelAdmin)
	}
	return admin.Archive(ctx, channelID)
}

func (h *Handler) adminFor(sess state.Session) channelAdmin {
	if h.td != nil && strings.HasPrefix(sess.ChannelID, "terminal/") {
		return h.td
	}
	if admin, routed := h.gatewayRoute(sess.Owned, sess.Gateways); routed {
		return admin
	}
	return h.d
}

func (h *Handler) gatewayRoute(owned bool, gateways []string) (channelAdmin, bool) {
	if owned || len(gateways) != 1 || h.gatewayAdmins == nil {
		return nil, false
	}
	if admin, ok := h.gatewayAdmins[gateways[0]]; ok && admin != nil {
		return admin, true
	}
	return nil, true
}

func (h *Handler) announcingAdmin(adopted string, gateways []string, home channelAdmin) channelAdmin {
	if adopted == "" {
		return home
	}
	if admin, routed := h.gatewayRoute(false, gateways); routed {
		return admin
	}
	return home
}

// ChannelRef returns how the gateway that holds the channel of session refers to it.
func (h *Handler) ChannelRef(session state.Session) string {
	return channelRef(h.adminFor(session), session.ChannelID)
}

func channelRef(admin channelAdmin, channelID string) string {
	if admin == nil {
		return channelID
	}
	return admin.ChannelRef(channelID)
}

// CheckGatewaySalon reports whether channelID exists for the gateway kind, creating nothing.
func (h *Handler) CheckGatewaySalon(ctx context.Context, kind, channelID string) error {
	admin := h.gatewayAdmins[kind]
	if admin == nil {
		return h.failure(clitext.HostErrNoChannelAdmin, nil, ErrNoChannelAdmin)
	}
	kind, err := admin.Kind(ctx, channelID)
	if err != nil {
		return h.causedBy(clitext.HostErrInspectChannel, clitext.Params{}, err)
	}
	if kind == state.HomeCategory || kind == state.HomeForum {
		return h.failure(clitext.HostErrSalonNotText, nil, ErrSalonNotText)
	}
	return nil
}

func (h *Handler) tidyChannel(ctx context.Context, sess state.Session) string {
	return h.tidyGatewaySalons(ctx, sess) + h.tidyHomeChannel(ctx, sess)
}

func (h *Handler) tidyGatewaySalons(ctx context.Context, sess state.Session) string {
	var note strings.Builder
	opened := sess.OpenedSalons()
	for _, kind := range slices.Sorted(maps.Keys(opened)) {
		if err := h.DiscardGatewaySalon(ctx, kind, opened[kind]); err != nil {
			note.WriteString("\n" + h.text(clitext.SessionChannelLeftOpen, nil) + h.causeDetail(err))
		}
	}
	return note.String()
}

func (h *Handler) tidyHomeChannel(ctx context.Context, sess state.Session) string {
	if !sess.Owned {
		return ""
	}
	admin := h.adminFor(sess)
	if admin == nil {
		return "\n" + h.text(clitext.SessionChannelLeftOpen, nil) + h.causeDetail(h.failure(clitext.HostErrNoChannelAdmin, nil, ErrNoChannelAdmin))
	}
	if err := admin.Archive(ctx, sess.ChannelID); err != nil {
		return "\n" + h.text(clitext.SessionChannelLeftOpen, nil) + h.causeDetail(err)
	}
	return ""
}
