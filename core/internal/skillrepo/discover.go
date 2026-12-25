package skillrepo

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const skillMarkdownFile = "SKILL.md"

// ErrLinkedSkill is the refusal of a folder that is a symbolic link.
var ErrLinkedSkill = errors.New("a folder that links elsewhere cannot be a skill")

// Candidate is a folder of a checkout that holds a skill, or the reason it cannot be one.
type Candidate struct {
	Name    string
	Dir     string
	Refused error
}

// Discover lists the folders at the top of root that hold a regular SKILL.md, the same rule the import of a local folder applies. A folder that links elsewhere is listed as refused, and hidden entries are skipped.
func Discover(root string) ([]Candidate, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var found []Candidate
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		dir := filepath.Join(root, name)
		if entry.Type()&fs.ModeSymlink != 0 {
			if isDirectory(dir) {
				found = append(found, Candidate{Name: name, Dir: dir, Refused: ErrLinkedSkill})
			}
			continue
		}
		if entry.IsDir() && hasSkillMarker(dir) {
			found = append(found, Candidate{Name: name, Dir: dir})
		}
	}
	return found, nil
}

func isDirectory(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}

func hasSkillMarker(dir string) bool {
	info, err := os.Lstat(filepath.Join(dir, skillMarkdownFile))
	return err == nil && info.Mode().IsRegular()
}

// Locate returns the directory of checkout that folder names, refusing a folder that leaves the checkout or is not a real directory.
func Locate(checkout, folder string) (string, error) {
	if err := CheckPath(folder); err != nil {
		return "", err
	}
	if folder == "" {
		return checkout, nil
	}
	isDir, err := isRealDirIn(checkout, folder)
	if err != nil || !isDir {
		return "", ErrPathRefused
	}
	return filepath.Join(checkout, folder), nil
}

func isRealDirIn(checkout, folder string) (bool, error) {
	root, err := os.OpenRoot(checkout)
	if err != nil {
		return false, err
	}
	info, statErr := root.Lstat(folder)
	closeErr := root.Close()
	if statErr != nil {
		return false, statErr
	}
	if closeErr != nil {
		return false, closeErr
	}
	return info.IsDir(), nil
}
