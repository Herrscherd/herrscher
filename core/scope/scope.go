// Package scope answers which memory project a piece of work belongs to. The
// terminal gateway asks at launch, from the directory the operator started in;
// the bridge asks again on a session's first prompt, against the projects the
// vault already knows. Neither of those two may import the other, so the rule
// lives here, in a leaf that depends on nothing but the standard library and the
// contracts that define what a scope name looks like.
package scope

import (
	"context"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

const gitTimeout = 2 * time.Second

const maxScopeLen = 128

// ProjectFromDir names the memory project work done in dir belongs to: the git
// repository dir is in, folded to a single stable scope segment. It answers ""
// when dir is in no repository, or when the repository's name carries nothing
// nameable: an unscoped session, which is what every session gets today, so ""
// is never a failure, only a silence.
//
// It resolves the repository's *common* git directory rather than the worktree,
// so every worktree of one repository answers with one project.
func ProjectFromDir(ctx context.Context, dir string) string {
	if dir == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	out, err := gitOutput(ctx, dir, "rev-parse", "--git-common-dir")
	if err != nil {
		return ""
	}
	common := strings.TrimSpace(string(out))
	if common == "" {
		return ""
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(dir, common)
	}
	common = filepath.Clean(common)
	root := strings.TrimSuffix(common, ".git")
	if filepath.Base(common) == ".git" {
		root = filepath.Dir(common)
	}
	return nameOf(filepath.Base(filepath.Clean(root)))
}

// RepoRoot is the top directory of the git worktree dir is in, or "" when dir
// is in no repository.
func RepoRoot(ctx context.Context, dir string) string {
	if dir == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	out, err := gitOutput(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	top := strings.TrimSpace(string(out))
	if top == "" {
		return ""
	}
	return filepath.Clean(top)
}

func gitOutput(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return gitenv.Command(ctx, append([]string{"-C", dir}, args...)...).Output()
}

// MatchProject picks, among the projects the vault already knows, the one a
// prompt is about. It answers "" when the prompt names none of them, which means
// "keep whatever the session launched with".
//
// The rule is deliberately the dullest one that can work: a known project named
// as a whole word wins, the earliest mention breaks a tie, and the longest name
// breaks a tie at the same place, so "herrscher-docs" is not read as
// "herrscher". This is the piece of the design most likely to be wrong in the
// field. It takes its whole world as arguments precisely so the vault-side
// registry that replaces it changes nothing above this line.
func MatchProject(prompt string, known []string) string {
	if prompt == "" || len(known) == 0 {
		return ""
	}
	lower := strings.ToLower(prompt)
	best, bestAt := "", -1
	for _, k := range known {
		name := nameOf(k)
		if name == "" {
			continue
		}
		pos := indexWord(lower, name)
		if pos < 0 {
			continue
		}
		if bestAt < 0 || pos < bestAt || (pos == bestAt && len(name) > len(best)) {
			best, bestAt = name, pos
		}
	}
	return best
}

// Name folds raw into the scope segment contracts would use, or "" when raw
// holds nothing nameable. Callers that take a project name from a human (an
// environment variable, a flag), run it through this so a value with a space in
// it is folded rather than refused: a typo in a setting must not be the reason a
// window opens on nothing.
func Name(raw string) string { return nameOf(raw) }

func nameOf(raw string) string {
	nameable := false
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			nameable = true
			break
		}
	}
	if !nameable {
		return ""
	}
	name := contracts.NormalizeScope(raw)
	if len(name) > maxScopeLen {
		return ""
	}
	return name
}

func indexWord(hay, needle string) int {
	for pos := 0; pos <= len(hay)-len(needle); {
		offset := strings.Index(hay[pos:], needle)
		if offset < 0 {
			return -1
		}
		found := pos + offset
		if boundaryBefore(hay, found) && boundaryAt(hay, found+len(needle)) {
			return found
		}
		pos = found + 1
	}
	return -1
}

func boundaryBefore(text string, pos int) bool {
	if pos <= 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(text[:pos])
	return notWord(r)
}

func boundaryAt(text string, pos int) bool {
	if pos >= len(text) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(text[pos:])
	return notWord(r)
}

func notWord(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }
