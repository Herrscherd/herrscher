package skills

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Herrscherd/herrscher/core/declaration"
)

const (
	learnedHomeDir    = ".herrscher"
	undeclaredRootDir = "skills"
	learnedDirMax     = 200
	learnedDirHashLen = 16
	learnedDirSep     = "."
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

// LearnedDirName is the folder a learned skill is projected under: its key with every byte outside ASCII letters, digits, '-' and '_' percent-escaped, and past 200 bytes a prefix of that escape followed by a short SHA-256 of the key, so distinct keys never share a folder and no name outgrows NAME_MAX.
func LearnedDirName(key string) string {
	escaped := escapeLearnedKey(key)
	if len(escaped) <= learnedDirMax {
		return escaped
	}
	sum := sha256.Sum256([]byte(key))
	budget := learnedDirMax - len(learnedDirSep) - hex.EncodedLen(learnedDirHashLen)
	return escapedPrefix(escaped, budget) + learnedDirSep + hex.EncodeToString(sum[:learnedDirHashLen])
}

func escapeLearnedKey(key string) string {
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

func escapedPrefix(escaped string, budget int) string {
	end := 0
	for end < len(escaped) {
		unit := 1
		if escaped[end] == '%' {
			unit = 3
		}
		if end+unit > budget {
			break
		}
		end += unit
	}
	return escaped[:end]
}

// IsLegacyLearnedDir reports whether a folder name under a learned root predates the escaped key encoding: every key holds a '/', so the encoding always writes a '%'.
func IsLegacyLearnedDir(name string) bool {
	return !strings.ContainsRune(name, '%')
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
