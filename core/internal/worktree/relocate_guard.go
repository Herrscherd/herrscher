package worktree

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	adminDir, err := adminDirIn(ctx, plan, worktreePath, own, expected)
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
	adminDir, err := usableAdminDir(ctx, filepath.Join(expected, worktreesDirName), linkedEntryName(plan), plan.ToPath, "", plan.sessionBranches())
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
	linked := strings.TrimSpace(target)
	if !filepath.IsAbs(linked) {
		linked = filepath.Join(plan.ToPath, linked)
	}
	linked = filepath.Clean(linked)
	if filepath.Base(filepath.Dir(linked)) != worktreesDirName {
		return ""
	}
	return filepath.Base(linked)
}

func adminDirIn(ctx context.Context, plan Relocation, worktreePath, ownCommon, expectedCommon string) (string, error) {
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
	return usableAdminDir(ctx, filepath.Join(expectedCommon, worktreesDirName), filepath.Base(gitDir), worktreePath, repositoryOfGitDir(ownCommon), plan.sessionBranches())
}

func usableAdminDir(ctx context.Context, worktreesDir, entryName, worktreePath, originalRepo string, branches []string) (string, error) {
	if !validEntryName(entryName) {
		return "", nil
	}
	adminDir := filepath.Join(worktreesDir, entryName)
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
	free, err := entryFreeFor(ctx, adminDir, worktreePath, originalRepo, branches)
	if err != nil || !free {
		return "", err
	}
	return adminDir, nil
}

func validEntryName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\`)
}

func entryFreeFor(ctx context.Context, adminDir, worktreePath, originalRepo string, branches []string) (bool, error) {
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(adminDir, adminGitdirName)))
	if os.IsNotExist(err) {
		return entryHeadOnBranch(ctx, adminDir, branches)
	}
	if err != nil {
		return false, err
	}
	linked := strings.TrimSpace(string(raw))
	if linked == "" {
		return entryHeadOnBranch(ctx, adminDir, branches)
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
	return entryPrunableOnBranch(ctx, filepath.Dir(filepath.Dir(adminDir)), linkedFolder, branches)
}

func entryHeadOnBranch(ctx context.Context, adminDir string, branches []string) (bool, error) {
	if _, err := os.Lstat(filepath.Join(adminDir, "HEAD")); os.IsNotExist(err) {
		return false, nil
	}
	cmd := exec.CommandContext(ctx, "git", "--git-dir="+adminDir, "symbolic-ref", "-q", "HEAD")
	out, err := cmd.Output()
	if _, refused := errors.AsType[*exec.ExitError](err); refused {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	ref, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "refs/heads/")
	return ok && slices.Contains(branches, ref), nil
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

func entryPrunableOnBranch(ctx context.Context, commonDir, folder string, branches []string) (bool, error) {
	cmd := exec.CommandContext(ctx, "git", "--git-dir="+commonDir, subWorktree, "list", "--porcelain", "-z")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return false, reason(stderr.String(), err)
	}
	current, prunable, onBranch := false, false, false
	for field := range bytes.SplitSeq(out, []byte{0}) {
		line := string(field)
		if listed, ok := strings.CutPrefix(line, "worktree "); ok {
			if current {
				break
			}
			current = samePath(filepath.Clean(filepath.FromSlash(listed)), folder)
			continue
		}
		if !current {
			continue
		}
		if line == "prunable" || strings.HasPrefix(line, "prunable ") {
			prunable = true
		}
		if branch, ok := strings.CutPrefix(line, "branch refs/heads/"); ok {
			onBranch = slices.Contains(branches, branch)
		}
	}
	return prunable && onBranch, nil
}

func (plan Relocation) sessionBranches() []string {
	var branches []string
	for _, branch := range []string{plan.FromBranch, plan.ToBranch} {
		if branch != "" {
			branches = append(branches, branch)
		}
	}
	return branches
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
