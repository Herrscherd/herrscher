package worktree

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/shellquote"
)

func (w *Worktreer) checkInstanceFolderOnDisk(plan Relocation) error {
	fromExists, err := exists(plan.FromPath)
	if err != nil {
		return NewFailure(w.messages, clitext.WorktreeInspect, clitext.Params{clitext.ParamPath: strconv.Quote(plan.FromPath), clitext.ParamErr: err}, err)
	}
	if !fromExists {
		return nil
	}
	folder := filepath.Dir(plan.ToPath)
	info, err := os.Lstat(folder)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return NewFailure(w.messages, clitext.WorktreeInspect, clitext.Params{clitext.ParamPath: strconv.Quote(folder), clitext.ParamErr: err}, err)
	}
	if !info.IsDir() {
		return w.instanceFolderTaken(plan)
	}
	gitEntry, err := exists(filepath.Join(folder, gitEntryName))
	if err != nil {
		return NewFailure(w.messages, clitext.WorktreeInspect, clitext.Params{clitext.ParamPath: strconv.Quote(folder), clitext.ParamErr: err}, err)
	}
	if gitEntry {
		return w.instanceFolderTaken(plan)
	}
	return nil
}

func (w *Worktreer) checkInstanceFolderUnregistered(ctx context.Context, plan Relocation) error {
	registered, err := w.registeredWorktree(ctx, plan.Repo, filepath.Dir(plan.ToPath))
	if err != nil {
		return err
	}
	if registered {
		return w.instanceFolderTaken(plan)
	}
	return nil
}

func (w *Worktreer) instanceFolderTaken(plan Relocation) error {
	return NewFailure(w.messages, clitext.WorktreeRelocateInstanceFolder, clitext.Params{
		clitext.ParamName:  strconv.Quote(plan.Name),
		clitext.ParamValue: strconv.Quote(w.instanceID),
		clitext.ParamPath:  strconv.Quote(filepath.Dir(plan.ToPath)),
	}, nil)
}

func (w *Worktreer) checkSameRepository(ctx context.Context, plan Relocation, worktreePath string) error {
	own, err := commonGitDir(ctx, worktreePath)
	if err != nil && plan.dir == dirMoved {
		return w.movedWorktreeUnlinked(ctx, plan, err)
	}
	if err != nil {
		return NewFailure(w.messages, clitext.WorktreeInspect, clitext.Params{clitext.ParamPath: strconv.Quote(worktreePath), clitext.ParamErr: err}, err)
	}
	expected, err := commonGitDir(ctx, plan.Repo)
	if err != nil {
		return NewFailure(w.messages, clitext.WorktreeInspect, clitext.Params{clitext.ParamPath: strconv.Quote(plan.Repo), clitext.ParamErr: err}, err)
	}
	if own == expected {
		return nil
	}
	params := clitext.Params{
		clitext.ParamName:   strconv.Quote(plan.Name),
		clitext.ParamPath:   strconv.Quote(worktreePath),
		clitext.ParamTarget: strconv.Quote(repositoryOfGitDir(own)),
		clitext.ParamRepo:   strconv.Quote(plan.Repo),
	}
	adminDir, err := adminDirIn(ctx, worktreePath, own, expected)
	if err != nil {
		return NewFailure(w.messages, clitext.WorktreeInspect, clitext.Params{clitext.ParamPath: strconv.Quote(worktreePath), clitext.ParamErr: err}, err)
	}
	if adminDir == "" {
		return NewFailure(w.messages, clitext.WorktreeRelocateForeignUnlinked, params, nil)
	}
	params[clitext.ParamCommand] = relinkCommand(worktreePath, adminDir)
	return NewFailure(w.messages, clitext.WorktreeRelocateForeignRepository, params, nil)
}

func (w *Worktreer) movedWorktreeUnlinked(ctx context.Context, plan Relocation, cause error) error {
	inspectFailure := NewFailure(w.messages, clitext.WorktreeInspect, clitext.Params{clitext.ParamPath: strconv.Quote(plan.ToPath), clitext.ParamErr: cause}, cause)
	expected, err := commonGitDir(ctx, plan.Repo)
	if err != nil {
		return inspectFailure
	}
	adminDir, err := usableAdminDir(ctx, filepath.Join(expected, worktreesDirName, linkedEntryName(plan)), plan.ToPath, "")
	if err != nil || adminDir == "" {
		return inspectFailure
	}
	return NewFailure(w.messages, clitext.WorktreeRelocateMovedUnlinked, clitext.Params{
		clitext.ParamName:    strconv.Quote(plan.Name),
		clitext.ParamPath:    strconv.Quote(plan.ToPath),
		clitext.ParamRepo:    strconv.Quote(plan.Repo),
		clitext.ParamErr:     cause,
		clitext.ParamCommand: relinkCommand(plan.ToPath, adminDir),
	}, cause)
}

func linkedEntryName(plan Relocation) string {
	link, err := os.ReadFile(filepath.Join(plan.ToPath, gitEntryName))
	if err != nil {
		return filepath.Base(plan.FromPath)
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(link)), "gitdir:")
	if !ok || strings.TrimSpace(target) == "" {
		return filepath.Base(plan.FromPath)
	}
	return filepath.Base(filepath.Clean(strings.TrimSpace(target)))
}

func adminDirIn(ctx context.Context, worktreePath, ownCommon, expectedCommon string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", worktreePath, "rev-parse", "--path-format=absolute", "--git-dir").Output()
	if err != nil {
		return "", err
	}
	gitDir := filepath.Clean(strings.TrimSpace(string(out)))
	if resolved, resolveErr := filepath.EvalSymlinks(gitDir); resolveErr == nil {
		gitDir = resolved
	}
	if filepath.Dir(gitDir) != filepath.Join(ownCommon, worktreesDirName) {
		return "", nil
	}
	return usableAdminDir(ctx, filepath.Join(expectedCommon, worktreesDirName, filepath.Base(gitDir)), worktreePath, repositoryOfGitDir(ownCommon))
}

func usableAdminDir(ctx context.Context, adminDir, worktreePath, originalRepo string) (string, error) {
	info, err := os.Lstat(adminDir)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", nil
	}
	free, err := entryFreeFor(ctx, adminDir, worktreePath, originalRepo)
	if err != nil || !free {
		return "", err
	}
	return adminDir, nil
}

func entryFreeFor(ctx context.Context, adminDir, worktreePath, originalRepo string) (bool, error) {
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(adminDir, adminGitdirName)))
	if os.IsNotExist(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	linked := strings.TrimSpace(string(raw))
	if linked == "" {
		return true, nil
	}
	if !filepath.IsAbs(linked) {
		linked = filepath.Join(adminDir, linked)
	}
	linkedFolder := filepath.Dir(filepath.Clean(linked))
	ownFolder, err := canonicalPathForComparison(worktreePath)
	if err != nil {
		return false, err
	}
	if samePath(linkedFolder, filepath.Clean(worktreePath)) || samePath(linkedFolder, ownFolder) {
		return true, nil
	}
	if originalRepo != "" {
		inside, insideErr := insideFolder(linkedFolder, originalRepo)
		if insideErr != nil || inside {
			return inside, insideErr
		}
	}
	return entryPrunable(ctx, filepath.Dir(filepath.Dir(adminDir)), linkedFolder)
}

func insideFolder(path, folder string) (bool, error) {
	canonical, err := canonicalPathForComparison(folder)
	if err != nil {
		return false, err
	}
	for _, root := range []string{filepath.Clean(folder), canonical} {
		if rest, ok := strings.CutPrefix(path, root+string(filepath.Separator)); ok && rest != "" {
			return true, nil
		}
	}
	return false, nil
}

func entryPrunable(ctx context.Context, commonDir, folder string) (bool, error) {
	cmd := exec.CommandContext(ctx, "git", "--git-dir="+commonDir, subWorktree, "list", "--porcelain", "-z")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return false, reason(stderr.String(), err)
	}
	current := false
	for field := range bytes.SplitSeq(out, []byte{0}) {
		line := string(field)
		if listed, ok := strings.CutPrefix(line, "worktree "); ok {
			current = samePath(filepath.Clean(filepath.FromSlash(listed)), folder)
			continue
		}
		if current && (line == "prunable" || strings.HasPrefix(line, "prunable ")) {
			return true, nil
		}
	}
	return false, nil
}

func relinkCommand(worktreePath, adminDir string) string {
	gitEntry := filepath.Join(worktreePath, gitEntryName)
	return "printf '%s\\n' " + shellquote.Quote("gitdir: "+adminDir) + " > " + shellquote.Quote(gitEntry) +
		" && printf '%s\\n' " + shellquote.Quote(gitEntry) + " > " + shellquote.Quote(filepath.Join(adminDir, adminGitdirName))
}

func commonGitDir(ctx context.Context, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", reason(stderr.String(), err)
	}
	common := filepath.Clean(strings.TrimSpace(string(out)))
	if resolved, resolveErr := filepath.EvalSymlinks(common); resolveErr == nil {
		return resolved, nil
	}
	return common, nil
}

func repositoryOfGitDir(gitDir string) string {
	if filepath.Base(gitDir) == gitEntryName {
		return filepath.Dir(gitDir)
	}
	return gitDir
}

func (w *Worktreer) checkMovedBranch(ctx context.Context, plan Relocation) error {
	tip, err := w.BranchAt(ctx, plan.ToPath)
	if err != nil {
		return err
	}
	if tip != plan.FromBranch && tip != plan.ToBranch {
		return NewFailure(w.messages, clitext.WorktreeOtherBranch, clitext.Params{clitext.ParamPath: strconv.Quote(plan.ToPath), clitext.ParamTip: strconv.Quote(tip), clitext.ParamBranch: strconv.Quote(plan.ToBranch)}, nil)
	}
	present, err := w.BranchExistsAt(ctx, plan.Repo, tip)
	if err != nil || present {
		return err
	}
	renamed := plan.ToBranch
	if tip == plan.ToBranch {
		renamed = plan.FromBranch
	}
	renamedPresent, err := w.BranchExistsAt(ctx, plan.Repo, renamed)
	if err != nil {
		return err
	}
	params := clitext.Params{
		clitext.ParamName:   strconv.Quote(plan.Name),
		clitext.ParamPath:   strconv.Quote(plan.ToPath),
		clitext.ParamTip:    strconv.Quote(tip),
		clitext.ParamBranch: strconv.Quote(renamed),
	}
	if !renamedPresent {
		return NewFailure(w.messages, clitext.WorktreeRelocateBranchesGone, params, nil)
	}
	params[clitext.ParamCommand] = "git -C " + shellquote.Quote(plan.ToPath) + " symbolic-ref HEAD " + shellquote.Quote("refs/heads/"+renamed)
	return NewFailure(w.messages, clitext.WorktreeRelocateHeadGone, params, nil)
}
