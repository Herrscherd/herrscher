package sessiondiff

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

const (
	nameStartsWith = iota
	nameContains
	pathContains
	fileRanks
)

// FileList is the paths of a worktree that git tracks or would add, filtered and capped.
type FileList struct {
	Files     []string `json:"files"`
	Truncated bool     `json:"truncated"`
}

// ListFiles returns the paths of the worktree at dir that are tracked or not ignored and still on disk, relative to dir with slashes. An empty query keeps every path in alphabetical order; otherwise a path is kept when its name or its path contains the query without regard to case, and the names that start with it come first, then the names that contain it, then the paths that only contain it. At most limit paths are returned and Truncated says whether some were left out.
func ListFiles(ctx context.Context, dir, query string, limit int) (FileList, error) {
	stream, err := startStream(ctx, dir, nil, "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	if err != nil {
		return FileList{}, err
	}
	selection := newFileSelection(limit)
	err = selectFiles(newNULScanner(stream.out), dir, strings.ToLower(query), &selection)
	err = stream.finish(err != nil, err)
	if err != nil {
		return FileList{}, err
	}
	return selection.list(), nil
}

func selectFiles(scanner *bufio.Scanner, dir, query string, selection *fileSelection) error {
	for {
		token, ok := nextToken(scanner)
		if !ok {
			return scanError(scanner)
		}
		if token == "" {
			continue
		}
		rank, matched := rankPath(token, query)
		if !matched {
			continue
		}
		present, err := onDisk(filepath.Join(dir, token))
		if err != nil {
			return err
		}
		if present {
			selection.add(token, rank)
		}
	}
}

func onDisk(full string) (bool, error) {
	_, err := os.Lstat(full)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("stat listed file: %w", err)
	}
	return true, nil
}

func rankPath(file, query string) (int, bool) {
	if query == "" {
		return nameStartsWith, true
	}
	name := strings.ToLower(path.Base(file))
	switch {
	case strings.HasPrefix(name, query):
		return nameStartsWith, true
	case strings.Contains(name, query):
		return nameContains, true
	case strings.Contains(strings.ToLower(file), query):
		return pathContains, true
	}
	return 0, false
}

type fileSelection struct {
	limit  int
	total  int
	groups [fileRanks][]string
}

func newFileSelection(limit int) fileSelection {
	return fileSelection{limit: limit}
}

func (s *fileSelection) add(file string, rank int) {
	group := s.groups[rank]
	idx, found := slices.BinarySearch(group, file)
	if found {
		return
	}
	s.total++
	if idx >= s.limit {
		return
	}
	group = slices.Insert(group, idx, file)
	if len(group) > s.limit {
		group = group[:s.limit]
	}
	s.groups[rank] = group
}

func (s *fileSelection) list() FileList {
	files := slices.Concat(s.groups[nameStartsWith], s.groups[nameContains], s.groups[pathContains])
	if len(files) > s.limit {
		files = files[:s.limit]
	}
	if files == nil {
		files = []string{}
	}
	return FileList{Files: files, Truncated: s.total > s.limit}
}
