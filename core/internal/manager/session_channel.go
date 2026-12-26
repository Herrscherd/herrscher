package manager

import (
	"context"
	"fmt"
	"path/filepath"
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

func (h *Handler) tidyChannel(ctx context.Context, sess state.Session) string {
	var note strings.Builder
	for _, left := range h.homes.Tidy(ctx, sess.Conversation()) {
		note.WriteString("\n" + h.text(clitext.SessionChannelLeftOpen, nil) + h.causeDetail(left))
	}
	return note.String()
}
