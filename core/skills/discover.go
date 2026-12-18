package skills

import (
	"bufio"
	"bytes"
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	frontmatterFence = "---"
)

// Discover scans each root for immediate <root>/<name>/SKILL.md entries, parses
// their frontmatter, and returns the valid skills. De-duplication is by Name
// with earlier roots winning, so a repo skill overrides a global one of the same
// name. A missing root, an unreadable entry, or a SKILL.md without a name is
// skipped, never fatal. The skills come back sorted by Name.
func Discover(roots []string) []Skill {
	out, _ := discover(roots, nil)
	return out
}

func discover(roots []string, prev map[string]Skill) ([]Skill, []string) {
	seen := make(map[string]bool)
	var out []Skill
	var reread []string
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			skill, fresh, ok := loadSkill(filepath.Join(root, entry.Name()), prev)
			if !ok || seen[skill.Name] {
				continue
			}
			seen[skill.Name] = true
			if fresh {
				reread = append(reread, skill.bodyPath)
			}
			out = append(out, skill)
		}
	}
	slices.SortFunc(out, func(first, second Skill) int {
		return cmp.Compare(first.Name, second.Name)
	})
	return out, reread
}

func loadSkill(dir string, prev map[string]Skill) (Skill, bool, bool) {
	path := filepath.Join(dir, "SKILL.md")
	info, err := os.Stat(path)
	if err != nil {
		return Skill{}, false, false
	}
	now := fileStamp{mod: info.ModTime(), size: info.Size()}
	if s, ok := prev[path]; ok && s.stamp == now {
		return s, false, true
	}
	content, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return Skill{}, false, false
	}
	front, ok := parseFrontmatter(content)
	if !ok || front.name == "" {
		return Skill{}, false, false
	}
	return Skill{Name: front.name, Description: front.description, Version: front.version, Dir: dir, bodyPath: path, stamp: now}, true, true
}

type frontmatter struct {
	name        string
	description string
	version     string
}

func parseFrontmatter(content []byte) (frontmatter, bool) {
	var front frontmatter
	scanner := bufio.NewScanner(bytes.NewReader(content))
	if !scanner.Scan() || strings.TrimSpace(scanner.Text()) != frontmatterFence {
		return frontmatter{}, false
	}
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == frontmatterFence {
			return front, true
		}
		key, val, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		switch strings.TrimSpace(key) {
		case "name":
			front.name = strings.TrimSpace(val)
		case "description":
			front.description = strings.TrimSpace(val)
		case "version":
			front.version = strings.TrimSpace(val)
		}
	}
	return frontmatter{}, false
}
