package lifecycle

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
)

type bannerCodes struct {
	plain, model, noRepo, noRepoModel contracts.Code
}

func (c bannerCodes) code(repository, model string) contracts.Code {
	switch {
	case repository == "" && model == "":
		return c.noRepo
	case repository == "":
		return c.noRepoModel
	case model == "":
		return c.plain
	}
	return c.model
}

func bannerOf(planned *birth, placed workplace.Placed, servers ServerChoice) []contracts.Notice {
	var notices []contracts.Notice
	if !placed.Homeless {
		notices = append(notices, placeNotice(planned, placed))
	}
	if servers.Applied {
		notices = append(notices, serversNotice(servers))
	}
	if placed.Asked != "" && placed.Asked != placed.Base {
		notices = append(notices, baseIgnoredNotice(placed.Asked, planned.wanted.Shared))
	}
	return notices
}

func placeNotice(planned *birth, placed workplace.Placed) contracts.Notice {
	runtime := planned.session.Runtime
	args := []contracts.Arg{contracts.Text("Name", planned.session.Name)}
	if placed.Directory != "" {
		args = append(args, contracts.Text("Project", filepath.Base(placed.Directory)), contracts.Text("Repo", " ("+code(placed.Directory)+")"))
	}
	args = append(args, contracts.Text("Command", code(runtime.Cmd)))
	codes := bannerCodes{plain: contracts.CodeSessionBannerNotGit, model: contracts.CodeSessionBannerNotGitModel, noRepo: contracts.CodeSessionBannerNoRepoNotGit, noRepoModel: contracts.CodeSessionBannerNoRepoNotGitModel}
	switch {
	case placed.Folder != "":
		codes = bannerCodes{plain: contracts.CodeSessionBannerWorktree, model: contracts.CodeSessionBannerWorktreeModel, noRepo: contracts.CodeSessionBannerNoRepoWorktree, noRepoModel: contracts.CodeSessionBannerNoRepoWorktreeModel}
		args = append(args, contracts.Text("Path", code(placed.Folder)), contracts.Text("Branch", code(placed.Branch)))
	case planned.wanted.Shared:
		codes = bannerCodes{plain: contracts.CodeSessionBannerShared, model: contracts.CodeSessionBannerSharedModel, noRepo: contracts.CodeSessionBannerNoRepoShared, noRepoModel: contracts.CodeSessionBannerNoRepoSharedModel}
	}
	if runtime.Model != "" {
		args = append(args, contracts.Text("Model", code(runtime.Model)))
	}
	return contracts.Notice{Code: codes.code(placed.Directory, runtime.Model), Args: args}
}

func code(text string) string {
	return fmt.Sprintf("%#q", text)
}

func serversNotice(servers ServerChoice) contracts.Notice {
	role := contracts.Text("Role", servers.Role)
	kept := contracts.Text("Kept", strings.Join(servers.Kept, ", "))
	dropped := contracts.Text("Dropped", strings.Join(servers.Dropped, ", "))
	switch {
	case len(servers.Kept) == 0 && len(servers.Dropped) == 0:
		return contracts.Notice{Code: contracts.CodeSessionMCPProfileNone, Args: []contracts.Arg{role}}
	case len(servers.Kept) == 0:
		return contracts.Notice{Code: contracts.CodeSessionMCPProfileKeptNone, Args: []contracts.Arg{role, dropped}}
	case len(servers.Dropped) == 0:
		return contracts.Notice{Code: contracts.CodeSessionMCPProfileDroppedNone, Args: []contracts.Arg{role, kept}}
	}
	return contracts.Notice{Code: contracts.CodeSessionMCPProfile, Args: []contracts.Arg{role, kept, dropped}}
}

func baseIgnoredNotice(asked string, shared bool) contracts.Notice {
	ignored := contracts.CodeSessionBaseIgnored
	if shared {
		ignored = contracts.CodeSessionBaseIgnoredShared
	}
	return contracts.Notice{Code: ignored, Args: []contracts.Arg{contracts.Text("Ref", strconv.Quote(asked))}}
}
