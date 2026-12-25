package skillrepo

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

const (
	maxOriginBytes = 2048
	maxRefBytes    = 200
)

var (
	ErrOriginRefused = errors.New("the repository address is refused")
	ErrRefRefused    = errors.New("the branch or tag is refused")
	ErrPathRefused   = errors.New("the folder inside the repository is refused")
)

var remoteSchemes = []string{"https", "ssh", "git"}

// CheckOrigin refuses a repository address that carries credentials, starts an option or uses a transport a followed repository may not use.
func CheckOrigin(origin string) error {
	if origin == "" || len(origin) > maxOriginBytes || hasControlOrSpace(origin) || strings.HasPrefix(origin, "-") {
		return ErrOriginRefused
	}
	if err := gitenv.RefuseCloneOrigin(origin); err != nil {
		return fmt.Errorf("%w: %w", ErrOriginRefused, err)
	}
	if strings.Contains(origin, "://") {
		return checkURL(origin)
	}
	if strings.Contains(origin, "@") || isScpLike(origin) {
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
	if !allowedScheme(parsed.Scheme) || parsed.Host == "" {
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
	for _, allowed := range remoteSchemes {
		if scheme == allowed {
			return true
		}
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
