package sessiondiff

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

const branchFieldSeparator = "\t"

// LocalBranch is a local branch with its last commit time and, when a base is given, its distance from that base.
type LocalBranch struct {
	Name       string
	LastCommit int64
	Compared   bool
	Ahead      int
	Behind     int
}

// IsMerged reports whether every commit of the branch is reachable from the base it was compared with.
func (b LocalBranch) IsMerged() bool {
	return b.Compared && b.Ahead == 0
}

// LocalBranches returns the local branches of the repository at dir, sorted by name, each compared with base when base is not empty.
func LocalBranches(ctx context.Context, dir, base string) ([]LocalBranch, error) {
	format := "%(refname:lstrip=2)" + branchFieldSeparator + "%(committerdate:unix)"
	if base != "" {
		format += branchFieldSeparator + "%(ahead-behind:" + base + ")"
	}
	out, err := gitRaw(ctx, dir, "for-each-ref", "--sort=refname", "--format="+format, "refs/heads/")
	if err != nil {
		return nil, err
	}
	branches := []LocalBranch{}
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		branch, err := parseLocalBranch(line, base != "")
		if err != nil {
			return nil, err
		}
		branches = append(branches, branch)
	}
	return branches, nil
}

func parseLocalBranch(line string, compared bool) (LocalBranch, error) {
	fields := strings.Split(line, branchFieldSeparator)
	wanted := 2
	if compared {
		wanted = 3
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
	if len(counts) != 2 {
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
