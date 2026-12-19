package sessiondiff

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const (
	branchFieldSeparator = "\t"
	branchRecordFields   = 2
	comparedRecordFields = 3
	distanceFields       = 2
	maxLocalBranches     = 500
)

func aheadBehindAtom(commit string) string {
	return "%(ahead-behind:" + commit + ")"
}

// LocalBranch is a local branch with its last commit time and, when a base is given, its distance from that base.
type LocalBranch struct {
	Name       string
	LastCommit int64
	Commit     string
	Compared   bool
	Ahead      int
	Behind     int
}

// IsMerged reports whether every commit of the branch is reachable from the base it was compared with.
func (b LocalBranch) IsMerged() bool {
	return b.Compared && b.Ahead == 0
}

const (
	localRefPrefix   = "refs/heads/"
	remoteRefPrefix  = "refs/remotes/"
	originHeadSuffix = "/HEAD"
)

// LocalBranches returns up to maxLocalBranches local branches of the repository at dir, most recently committed first, each compared with base when base resolves to a commit, and whether the list was truncated.
func LocalBranches(ctx context.Context, dir, base string) ([]LocalBranch, bool, error) {
	return localBranches(ctx, dir, base, localRefPrefix, aheadBehindAtom)
}

// RemoteBranches returns up to maxLocalBranches remote-tracking branches of the repository at dir, the symbolic HEAD of each remote left out, each compared with base like LocalBranches, and whether the list was truncated.
func RemoteBranches(ctx context.Context, dir, base string) ([]LocalBranch, bool, error) {
	branches, truncated, err := localBranches(ctx, dir, base, remoteRefPrefix, aheadBehindAtom)
	return slices.DeleteFunc(branches, isSymbolicHead), truncated, err
}

func isSymbolicHead(branch LocalBranch) bool {
	return strings.HasSuffix(branch.Name, originHeadSuffix)
}

func localBranches(ctx context.Context, dir, base, prefix string, atom func(string) string) ([]LocalBranch, bool, error) {
	commit, resolved := resolveCommit(ctx, dir, base)
	branches, truncated, err := listBranches(ctx, dir, prefix, commit, resolved, atom)
	if err != nil && resolved {
		branches, truncated, err = listBranchesByRevList(ctx, dir, prefix, commit)
	}
	return branches, truncated, err
}

// BranchDistance measures the local branch name against base at the commit it points to, which it returns, and reports whether the branch exists.
func BranchDistance(ctx context.Context, dir, base, name string) (LocalBranch, bool, error) {
	commit, exists := resolveCommit(ctx, dir, "refs/heads/"+name)
	if !exists {
		return LocalBranch{}, false, nil
	}
	ahead, behind, err := countDistance(ctx, dir, base, commit)
	if err != nil {
		return LocalBranch{}, false, err
	}
	return LocalBranch{Name: name, Commit: commit, Compared: true, Ahead: ahead, Behind: behind}, true, nil
}

func resolveCommit(ctx context.Context, dir, base string) (string, bool) {
	if base == "" {
		return "", false
	}
	commit, err := gitOutput(ctx, dir, "rev-parse", "--verify", "--quiet", base+"^{commit}")
	if err != nil || commit == "" {
		return "", false
	}
	return commit, true
}

func listBranches(ctx context.Context, dir, prefix, commit string, compared bool, atom func(string) string) ([]LocalBranch, bool, error) {
	format := "%(refname:lstrip=2)" + branchFieldSeparator + "%(committerdate:unix)"
	if compared {
		format += branchFieldSeparator + atom(commit)
	}
	out, err := gitRaw(ctx, dir, "for-each-ref",
		"--sort=refname", "--sort=-committerdate", "--count="+strconv.Itoa(maxLocalBranches+1),
		"--format="+format, prefix)
	if err != nil {
		return nil, false, err
	}
	lines := nonEmptyLines(out)
	truncated := len(lines) > maxLocalBranches
	if truncated {
		lines = lines[:maxLocalBranches]
	}
	branches := make([]LocalBranch, 0, len(lines))
	for _, line := range lines {
		branch, err := parseLocalBranch(line, compared)
		if err != nil {
			return nil, false, err
		}
		branches = append(branches, branch)
	}
	return branches, truncated, nil
}

func listBranchesByRevList(ctx context.Context, dir, prefix, commit string) ([]LocalBranch, bool, error) {
	branches, truncated, err := listBranches(ctx, dir, prefix, "", false, aheadBehindAtom)
	if err != nil {
		return nil, false, err
	}
	for index := range branches {
		ahead, behind, err := countDistance(ctx, dir, commit, prefix+branches[index].Name)
		if err != nil {
			return nil, false, err
		}
		branches[index].Compared, branches[index].Ahead, branches[index].Behind = true, ahead, behind
	}
	return branches, truncated, nil
}

func nonEmptyLines(out string) []string {
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func parseLocalBranch(line string, compared bool) (LocalBranch, error) {
	fields := strings.Split(line, branchFieldSeparator)
	wanted := branchRecordFields
	if compared {
		wanted = comparedRecordFields
	}
	if len(fields) != wanted {
		return LocalBranch{}, fmt.Errorf("%w: unexpected branch record %q", ErrGit, line)
	}
	last, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return LocalBranch{}, fmt.Errorf("%w: last commit of %s: %w", ErrGit, fields[0], err)
	}
	branch := LocalBranch{Name: fields[0], LastCommit: last}
	if !compared {
		return branch, nil
	}
	counts := strings.Fields(fields[2])
	if len(counts) != distanceFields {
		return LocalBranch{}, fmt.Errorf("%w: distance of %s: %q", ErrGit, fields[0], fields[2])
	}
	if branch.Ahead, err = strconv.Atoi(counts[0]); err != nil {
		return LocalBranch{}, fmt.Errorf("%w: ahead of %s: %w", ErrGit, fields[0], err)
	}
	if branch.Behind, err = strconv.Atoi(counts[1]); err != nil {
		return LocalBranch{}, fmt.Errorf("%w: behind of %s: %w", ErrGit, fields[0], err)
	}
	branch.Compared = true
	return branch, nil
}
