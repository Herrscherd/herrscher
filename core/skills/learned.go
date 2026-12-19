package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Herrscherd/herrscher/core/declaration"
)

const (
	learnedHomeDir    = ".herrscher"
	undeclaredRootDir = "skills"
)

// LearnedHome is the directory a vendor is given so it loads the skills learned in dir.
func LearnedHome(dir string) string {
	return filepath.Join(dir, learnedHomeDir)
}

// LearnedRoots are where the skills learned in dir are projected, one SKILL.md per skill: under each directory a backend loads skills from, or under one of the host's own when none does.
func LearnedRoots(dir string) []string {
	dirs := declaration.SkillsDirs()
	if len(dirs) == 0 {
		dirs = []string{undeclaredRootDir}
	}
	return under(LearnedHome(dir), dirs)
}

// LearnedDirName is the folder a learned skill is projected under: its full key with every byte outside ASCII letters, digits, '-' and '_' percent-escaped, so distinct keys never share a folder.
func LearnedDirName(key string) string {
	var out strings.Builder
	for idx := range len(key) {
		if symbol := key[idx]; isDirByte(symbol) {
			_ = out.WriteByte(symbol)
		} else {
			fmt.Fprintf(&out, "%%%02X", symbol)
		}
	}
	return out.String()
}

func isDirByte(c byte) bool {
	return c == '-' || c == '_' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// LinkedLearnedDir names the first directory of the projection under dir that is a symbolic link, or "".
func LinkedLearnedDir(dir string) string {
	home := LearnedHome(dir)
	for _, root := range LearnedRoots(dir) {
		path := home
		if isLink(path) {
			return path
		}
		for part := range strings.SplitSeq(strings.TrimPrefix(root, home+string(filepath.Separator)), string(filepath.Separator)) {
			path = filepath.Join(path, part)
			if isLink(path) {
				return path
			}
		}
	}
	return ""
}

func isLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}
