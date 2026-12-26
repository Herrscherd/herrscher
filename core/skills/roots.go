package skills

import (
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/declaration"
)

// Roots is the search path of a session whose working directory is cwd: its
// repository skills, its learned skills, the user's skills, then the extra roots
// of the config. The engine and the /skills panel both read this list, so the
// panel lists every skill the menu can hide.
func Roots(cwd string, extra []string) []string {
	dirs := declaration.SkillsDirs()
	roots := append(under(cwd, dirs), LearnedRoots(cwd)...)
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, under(home, dirs)...)
	}
	return append(roots, extra...)
}

// ProjectionRoots returns the directories under dir where a backend loads skills, the place a session's projected library is written.
func ProjectionRoots(dir string) []string {
	return under(dir, declaration.SkillsDirs())
}

// SessionRoots is the search path of a session working in dir: the library projected for it under projected, when there is one, then Roots.
func SessionRoots(dir string, extra []string, projected string) []string {
	roots := Roots(dir, extra)
	if projected == "" {
		return roots
	}
	return append(ProjectionRoots(projected), roots...)
}

// Installed returns the skills installed under the user's home directory, the
// ones a backend loads outside any repository.
func Installed() []Skill {
	return Discover(InstalledRoots())
}

// InstalledRoots returns the directories under the user's home where skills are installed.
func InstalledRoots() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return under(home, declaration.SkillsDirs())
}

func under(base string, dirs []string) []string {
	joined := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		joined = append(joined, filepath.Join(base, filepath.FromSlash(dir)))
	}
	return joined
}
