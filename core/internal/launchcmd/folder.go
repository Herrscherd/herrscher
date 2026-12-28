package launchcmd

import (
	"os"
	"path/filepath"
	"strings"
)

// Folder returns the absolute folder a backend starts in: dir, or worktree when dir is empty. A relative one that names the current folder is the current folder.
func Folder(dir, worktree string) string {
	if dir == "" {
		dir = worktree
	}
	if dir == "" {
		return ""
	}
	dir = filepath.Clean(dir)
	if filepath.IsAbs(dir) {
		return dir
	}
	cwd, err := os.Getwd()
	if err != nil {
		return dir
	}
	cwd = filepath.Clean(cwd)
	suffix := string(os.PathSeparator) + dir
	if (os.PathSeparator == '\\' && strings.HasSuffix(strings.ToLower(cwd), strings.ToLower(suffix))) ||
		(os.PathSeparator != '\\' && strings.HasSuffix(cwd, suffix)) {
		return cwd
	}
	return filepath.Join(cwd, dir)
}

// RunFolder is the folder a command runs in for a session with the given dir and worktree: the one Folder names, else the current one.
func RunFolder(dir, worktree string) string {
	if folder := Folder(dir, worktree); folder != "" {
		return folder
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return cwd
}
