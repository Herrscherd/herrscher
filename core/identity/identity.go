// Package identity reads who the human at the keyboard is from git's own config.
package identity

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

const gitTimeout = 2 * time.Second

const baseIdentityKeys = `user\.name|user\.email`

// Identity is what git knows about the human at the keyboard, each field optional.
type Identity struct {
	Name   string `json:"name"`
	Email  string `json:"email"`
	Handle string `json:"handle"`
}

// FromDir reads the identity git would use for a commit made in dir, its handle read from handleKey.
func FromDir(ctx context.Context, dir, handleKey string) Identity {
	if dir == "" {
		return Identity{}
	}
	values := gitConfig(ctx, dir, handleKey)
	return Identity{
		Name:   values["user.name"],
		Email:  values["user.email"],
		Handle: values[handleKey],
	}
}

func identityKeys(handleKey string) string {
	if handleKey == "" {
		return "^(" + baseIdentityKeys + ")$"
	}
	return "^(" + baseIdentityKeys + "|" + regexp.QuoteMeta(handleKey) + ")$"
}

func gitConfig(ctx context.Context, dir, handleKey string) map[string]string {
	values := make(map[string]string)
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	out, err := gitenv.Command(ctx, "-C", dir, "config", "--get-regexp", "-z", identityKeys(handleKey)).Output()
	if err != nil {
		return values
	}
	for _, record := range strings.Split(string(out), "\x00") {
		if record == "" {
			continue
		}
		key, value, _ := strings.Cut(record, "\n")
		values[key] = flatten(value)
	}
	return values
}

func flatten(raw string) string {
	return strings.TrimSpace(strings.Map(func(char rune) rune {
		if char == '\t' {
			return ' '
		}
		if unicode.IsControl(char) {
			return -1
		}
		return char
	}, raw))
}

// Empty reports whether git answered nothing at all.
func (i Identity) Empty() bool { return i.Name == "" && i.Email == "" && i.Handle == "" }

// String renders the identity on one line as "Name <mail> (@handle)", omitting what git did not answer.
func (i Identity) String() string {
	var parts []string
	if i.Name != "" {
		parts = append(parts, i.Name)
	}
	if i.Email != "" {
		parts = append(parts, "<"+i.Email+">")
	}
	if i.Handle != "" {
		parts = append(parts, "(@"+i.Handle+")")
	}
	return strings.Join(parts, " ")
}
