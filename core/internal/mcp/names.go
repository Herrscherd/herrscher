package mcp

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Herrscherd/herrscher/core/config"
)

var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`)

// InvalidNameError reports a server name outside the characters a server may carry: letters, digits, dash and underscore, starting with a letter or a digit, at most 32 characters.
type InvalidNameError struct {
	Name string
}

func (e *InvalidNameError) Error() string {
	return fmt.Sprintf("MCP server name %q is not valid", e.Name)
}

// InvalidEnvKeyError reports an environment variable name of a server that cannot be kept: empty, holding '=', a NUL or a line break, or giving a vault entry name that is not valid.
type InvalidEnvKeyError struct {
	Server string
	Key    string
	Reason EnvKeyReason
}

// EnvKeyReason names why an environment variable name is refused.
type EnvKeyReason string

// The reasons an environment variable name is refused.
const (
	EnvKeyEmpty   EnvKeyReason = "empty"
	EnvKeyEquals  EnvKeyReason = "equals"
	EnvKeyNUL     EnvKeyReason = "nul"
	EnvKeyNewline EnvKeyReason = "newline"
	EnvKeyVault   EnvKeyReason = "vault"
)

func (e *InvalidEnvKeyError) Error() string {
	return fmt.Sprintf("environment variable %q of MCP server %q is not valid: %s", e.Key, e.Server, e.Reason)
}

// MissingEnvError reports an environment variable of a registered MCP server whose value the vault no longer holds.
type MissingEnvError struct {
	Server string
	Key    string
}

func (e *MissingEnvError) Error() string {
	return fmt.Sprintf("the vault holds no value for environment variable %q of MCP server %q, remove the server or add it again", e.Key, e.Server)
}

// ValidName reports whether name is a server name the registry accepts.
func ValidName(name string) bool {
	return namePattern.MatchString(name)
}

// CheckEnvKey returns the reason key cannot name an environment variable of server, or nil when it can.
func CheckEnvKey(server, key string) error {
	reason := envKeyReason(server, key)
	if reason == "" {
		return nil
	}
	return &InvalidEnvKeyError{Server: server, Key: key, Reason: reason}
}

func envKeyReason(server, key string) EnvKeyReason {
	switch {
	case key == "":
		return EnvKeyEmpty
	case strings.Contains(key, "="):
		return EnvKeyEquals
	case strings.ContainsRune(key, 0):
		return EnvKeyNUL
	case strings.ContainsAny(key, "\r\n"):
		return EnvKeyNewline
	case !config.ValidVaultName(VaultNameOfEnv(server, key)):
		return EnvKeyVault
	}
	return ""
}

// VaultNameOfEnv is the name of the vault entry that holds the value of an environment variable of an MCP server.
func VaultNameOfEnv(server, key string) string {
	return "mcp." + server + "." + key
}
