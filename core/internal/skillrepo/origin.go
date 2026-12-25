package skillrepo

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

const (
	maxOriginBytes = 2048
	maxRefBytes    = 200
)

// The errors name what was refused, never why git would refuse it.
var (
	ErrOriginRefused = errors.New("the repository address is refused")
	ErrRefRefused    = errors.New("the branch or tag is refused")
	ErrPathRefused   = errors.New("the folder inside the repository is refused")
	ErrLocalRelative = errors.New("a local repository must be given by its absolute path")
)

// CheckOrigin refuses a repository address that carries credentials, starts an option or uses a transport a followed repository may not use.
func CheckOrigin(origin string) error {
	if origin == "" || len(origin) > maxOriginBytes || hasControlOrSpace(origin) || strings.HasPrefix(origin, "-") {
		return ErrOriginRefused
	}
	if err := gitenv.RefuseCloneOrigin(origin); err != nil {
		return fmt.Errorf("%w: %w", ErrOriginRefused, err)
	}
	if strings.Contains(origin, "::") {
		return ErrOriginRefused
	}
	if strings.Contains(origin, "://") {
		return checkURL(origin)
	}
	if isAbsoluteLocal(origin) {
		return nil
	}
	if isScpLike(origin) {
		return checkScpLike(origin)
	}
	return ErrLocalRelative
}

func isAbsoluteLocal(origin string) bool {
	return filepath.IsAbs(origin) || isWindowsDrivePath(origin)
}

func isWindowsDrivePath(origin string) bool {
	return len(origin) >= 3 && origin[1] == ':' && isASCIILetter(origin[0]) && (origin[2] == '\\' || origin[2] == '/')
}

func isASCIILetter(char byte) bool {
	return char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z'
}

func checkScpLike(origin string) error {
	address := origin
	if atSign := strings.LastIndexByte(origin, '@'); atSign >= 0 {
		user := origin[:atSign]
		if user == "" || strings.ContainsAny(user, ":/") || strings.HasPrefix(user, "-") {
			return ErrOriginRefused
		}
		address = origin[atSign+1:]
	}
	host, _, _ := strings.Cut(address, ":")
	if host == "" || strings.HasPrefix(host, "-") || strings.Contains(host, "/") {
		return ErrOriginRefused
	}
	return nil
}

func checkURL(origin string) error {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.RawQuery != "" || parsed.Fragment != "" || hasCredentials(parsed) {
		return ErrOriginRefused
	}
	if parsed.Scheme == "file" {
		if parsed.Path == "" {
			return ErrOriginRefused
		}
		return nil
	}
	if !allowedScheme(parsed.Scheme) || parsed.Host == "" || strings.HasPrefix(parsed.Hostname(), "-") {
		return ErrOriginRefused
	}
	return nil
}

func hasCredentials(parsed *url.URL) bool {
	if parsed.User == nil {
		return false
	}
	_, secret := parsed.User.Password()
	return secret || parsed.Scheme != "ssh"
}

func allowedScheme(scheme string) bool {
	switch scheme {
	case "https", "ssh", "git":
		return true
	}
	return false
}

func isScpLike(origin string) bool {
	colon := strings.IndexByte(origin, ':')
	slash := strings.IndexByte(origin, '/')
	return colon >= 0 && (slash < 0 || colon < slash)
}

// CheckRef refuses a branch or tag name git would not accept as a plain name or that could be read as an option. An empty ref means the default branch.
func CheckRef(ref string) error {
	if ref == "" {
		return nil
	}
	if len(ref) > maxRefBytes || hasControlOrSpace(ref) || strings.HasPrefix(ref, "-") || strings.HasPrefix(ref, "/") || strings.HasSuffix(ref, "/") || strings.HasSuffix(ref, ".lock") || strings.Contains(ref, "..") || strings.ContainsAny(ref, "~^:?*[\\@") {
		return ErrRefRefused
	}
	return nil
}

// CheckPath refuses a folder inside the repository that leaves it, is not a plain relative path or is not a valid file system path. An empty path means the root of the repository.
func CheckPath(folder string) error {
	if folder == "" {
		return nil
	}
	if !fs.ValidPath(folder) || folder == "." {
		return ErrPathRefused
	}
	return nil
}

func hasControlOrSpace(text string) bool {
	for _, char := range text {
		if char <= ' ' || char == 0x7f {
			return true
		}
	}
	return false
}
