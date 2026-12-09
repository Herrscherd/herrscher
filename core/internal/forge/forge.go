// Package forge lists the repositories of the forge host a herrscher host is
// connected to and clones them, through the contracts forge port. Its token
// reaches git only through the environment, and only for that forge host over
// https; every other clone runs without it.
package forge

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/redact"
)

const (
	tokenUser    = "x-access-token"
	subClone     = "clone"
	redactedMark = "[redacted]"
)

// ErrRepoSpec matches a clone spec that names no repository the clone can reach.
var ErrRepoSpec = errors.New("invalid repo spec")

// MaxPages bounds how many pages CollectPages fetches before it stops.
const MaxPages = 20

// ErrTooManyPages matches a listing that still has a next page after MaxPages pages.
var ErrTooManyPages = errors.New("listing has more pages than the bound")

var specRe = regexp.MustCompile(`^[\w.\-]+/[\w.\-]+$`)

// Repo is one remote repository discovered on the forge host of a Client.
type Repo struct {
	FullName string
	CloneURL string
	Desc     string
}

// Spec is the clone spec that reaches the repository on the forge host of the
// Client that listed it: its owner/name.
func (r Repo) Spec() string {
	return r.FullName
}

type runner interface {
	run(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error)
}

type execRunner struct{}

func (execRunner) run(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	var cmd *exec.Cmd
	if name == "git" {
		cmd = gitenv.CommandIn(ctx, dir, args...)
	} else {
		cmd = exec.CommandContext(ctx, name, args...)
		cmd.Dir = dir
		cmd.Env = gitenv.Environ()
	}
	gitenv.Extend(cmd, env)
	return cmd.CombinedOutput()
}

type openForge func(ctx context.Context, host contracts.ForgeHost) (contracts.Forge, error)

// Client lists and clones the repositories of one forge host.
type Client struct {
	creds contracts.ForgeCredentials
	host  contracts.ForgeHost
	open  openForge
	r     runner
}

// New returns a Client for the forge host, reached through the forge plugin
// with creds as the port that supplies its token. A nil creds holds no token:
// the client lists no repository and clones anonymously.
func New(creds contracts.ForgeCredentials, host contracts.ForgeHost) *Client {
	if creds == nil {
		creds = unconnected{}
	}
	open := func(ctx context.Context, host contracts.ForgeHost) (contracts.Forge, error) {
		return forgeport.Open(ctx, forgeport.Family(), host, creds)
	}
	return newClient(creds, host, open, execRunner{})
}

type unconnected struct{}

func (unconnected) Token(context.Context, contracts.ForgeHost) (contracts.ForgeToken, error) {
	return contracts.ForgeToken{}, contracts.ErrForgeNotConnected
}

func (unconnected) Invalidate(context.Context, contracts.ForgeHost) {}

func newClient(creds contracts.ForgeCredentials, host contracts.ForgeHost, open openForge, r runner) *Client {
	return &Client{creds: creds, host: host, open: open, r: r}
}

// List returns the repositories of the forge host, when the host holds a
// credential for it. A host without a credential lists no repository and no
// error.
func (c *Client) List(ctx context.Context) ([]Repo, error) {
	forge, err := c.open(ctx, c.host)
	if err != nil {
		return nil, notConnectedAsEmpty(err, "forge open")
	}
	items, err := CollectPages(ctx, forge.Repositories)
	if err != nil {
		return nil, notConnectedAsEmpty(err, "forge repositories")
	}
	return forgeRepos(items), nil
}

// CollectPages fetches every page of a listing, following each cursor from the
// first page, and returns the items in order. It stops with an error wrapping
// ErrTooManyPages when a MaxPages-th page still names a next one.
func CollectPages[T any](ctx context.Context, fetch func(context.Context, contracts.PageRequest) (contracts.Page[T], error)) ([]T, error) {
	var items []T
	var cursor contracts.PageCursor
	for fetched := 1; ; fetched++ {
		page, err := fetch(ctx, contracts.PageRequest{Cursor: cursor, Limit: contracts.MaxPageLimit})
		if err != nil {
			return nil, err
		}
		items = append(items, page.Items...)
		if page.Next == "" {
			return items, nil
		}
		if fetched == MaxPages {
			return nil, fmt.Errorf("%w after %d pages", ErrTooManyPages, MaxPages)
		}
		cursor = page.Next
	}
}

// CollectUpTo fetches pages until limit items pass keep or the listing ends, and
// reports whether items were left out. It reads at most MaxPages pages.
func CollectUpTo[T any](ctx context.Context, limit int, keep func(T) bool, fetch func(context.Context, contracts.PageRequest) (contracts.Page[T], error)) ([]T, bool, error) {
	var items []T
	var cursor contracts.PageCursor
	for fetched := 1; fetched <= MaxPages; fetched++ {
		page, err := fetch(ctx, contracts.PageRequest{Cursor: cursor, Limit: contracts.MaxPageLimit})
		if err != nil {
			return nil, false, err
		}
		for _, item := range page.Items {
			if keep(item) {
				items = append(items, item)
			}
		}
		if len(items) > limit {
			return items[:limit], true, nil
		}
		if page.Next == "" {
			return items, false, nil
		}
		if len(items) == limit {
			return items, true, nil
		}
		cursor = page.Next
	}
	return items, true, nil
}

func notConnectedAsEmpty(err error, label string) error {
	if errors.Is(err, contracts.ErrForgeNotConnected) {
		return nil
	}
	return fmt.Errorf("%s: %w", label, err)
}

func forgeRepos(items []contracts.ForgeRepo) []Repo {
	out := make([]Repo, 0, len(items))
	for _, item := range items {
		ref := item.Repo()
		out = append(out, Repo{
			FullName: ref.Namespace() + "/" + ref.Name(),
			CloneURL: item.CloneURL(),
			Desc:     item.Description(),
		})
	}
	return out
}

// Clone clones spec into workspace and returns the project dir. spec is
// owner/name on the forge host, or a clone URL over https or ssh. An existing
// target is returned as-is, before any credential is read. The token goes to git
// only for the forge host over https and only when the host holds a valid one;
// any other clone runs anonymously.
func (c *Client) Clone(ctx context.Context, spec, workspace string) (string, error) {
	target, err := parseCloneTarget(spec, c.host)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(workspace, target.name)
	if _, statErr := os.Stat(dir); statErr == nil {
		return dir, nil
	}
	token, tokenErr := forgeToken(ctx, c.creds, target)
	if tokenErr != nil {
		return "", fmt.Errorf("clone %s: %w", target.label, tokenErr)
	}
	env := gitEnvironment(target.host, token)
	out, err := c.r.run(ctx, workspace, env, "git", subClone, "--", target.cloneURL, dir)
	if err != nil {
		return "", fmt.Errorf("git clone: %s: %w", scrub(out, token), err)
	}
	return dir, nil
}

type cloneTarget struct {
	name      string
	label     string
	host      contracts.ForgeHost
	cloneURL  string
	forgeHTTP bool
}

var intranetHostRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*(:\d+)?$`)

func parseCloneTarget(spec string, forgeHost contracts.ForgeHost) (cloneTarget, error) {
	if specRe.MatchString(spec) {
		return ownerNameTarget(spec, forgeHost)
	}
	if !hasCloneScheme(spec) {
		return cloneTarget{}, invalidSpec(spec)
	}
	ref, err := contracts.ParseRepoRef(spec)
	if err != nil {
		return intranetTarget(spec)
	}
	https := strings.HasPrefix(spec, "https://")
	return cloneTarget{
		name:      ref.Name(),
		label:     ref.String(),
		host:      ref.Host(),
		cloneURL:  spec,
		forgeHTTP: https && ref.Host() == forgeHost,
	}, nil
}

func intranetTarget(spec string) (cloneTarget, error) {
	host, repoPath, ok := cloneLocation(spec)
	if !ok || !intranetHostRe.MatchString(host) || strings.ContainsAny(spec, "?#") {
		return cloneTarget{}, invalidSpec(spec)
	}
	name := path.Base(strings.TrimSuffix(repoPath, ".git"))
	if name == "." || name == ".." || name == "/" || strings.HasPrefix(name, "-") {
		return cloneTarget{}, invalidSpec(spec)
	}
	return cloneTarget{name: name, label: displaySpec(spec), cloneURL: spec}, nil
}

func ownerNameTarget(spec string, forgeHost contracts.ForgeHost) (cloneTarget, error) {
	ref, err := contracts.ParseRepoRef(forgeHost.String() + "/" + spec)
	if err != nil {
		return cloneTarget{}, invalidSpec(spec)
	}
	return cloneTarget{
		name:      ref.Name(),
		label:     ref.String(),
		host:      ref.Host(),
		cloneURL:  "https://" + forgeHost.String() + "/" + ref.Namespace() + "/" + ref.Name() + ".git",
		forgeHTTP: true,
	}, nil
}

func invalidSpec(spec string) error {
	return fmt.Errorf("%w: %q", ErrRepoSpec, displaySpec(spec))
}

func displaySpec(spec string) string {
	if parsed, err := url.Parse(spec); err == nil && parsed.Host != "" {
		parsed.User = nil
		parsed.RawQuery = ""
		parsed.Fragment = ""
		return parsed.String()
	}
	if strings.Contains(spec, "://") {
		if strings.ContainsAny(spec, "@?#") {
			return redactedMark
		}
		return spec
	}
	return displayScpSpec(spec)
}

func displayScpSpec(spec string) string {
	userEnd := strings.LastIndex(spec, "@")
	if userEnd < 0 {
		if strings.ContainsAny(spec, "?#") {
			return redactedMark
		}
		return spec
	}
	hostAndPath := spec[userEnd+1:]
	if strings.ContainsAny(hostAndPath, "?#") {
		return redactedMark
	}
	return redactedMark + "@" + hostAndPath
}

func hasCloneScheme(spec string) bool {
	return strings.HasPrefix(spec, "https://") || strings.HasPrefix(spec, "ssh://") || strings.HasPrefix(spec, "git@")
}

func cloneLocation(spec string) (string, string, bool) {
	switch {
	case strings.HasPrefix(spec, "git@"):
		host, repoPath, found := strings.Cut(strings.TrimPrefix(spec, "git@"), ":")
		return host, repoPath, found
	case strings.HasPrefix(spec, "ssh://"):
		return urlLocation(strings.TrimPrefix(spec, "ssh://"))
	case strings.HasPrefix(spec, "https://"):
		return urlLocation(strings.TrimPrefix(spec, "https://"))
	}
	return "", "", false
}

func urlLocation(rest string) (string, string, bool) {
	authority, repoPath, found := strings.Cut(rest, "/")
	if !found {
		return "", "", false
	}
	userinfo, host := "", authority
	if at := strings.LastIndex(authority, "@"); at >= 0 {
		userinfo, host = authority[:at], authority[at+1:]
	}
	return host, repoPath, !strings.HasPrefix(userinfo, "-")
}

func forgeToken(ctx context.Context, creds contracts.ForgeCredentials, target cloneTarget) (contracts.ForgeToken, error) {
	if !target.forgeHTTP {
		return contracts.ForgeToken{}, nil
	}
	return hostToken(ctx, creds, target.host)
}

// GitEnvironment returns the environment that runs git against host. It stops git
// from prompting and, when creds holds a valid token for host, carries that token
// in GIT_CONFIG_* values only, never on a command line. Without a token the
// environment holds no credential.
func GitEnvironment(ctx context.Context, creds contracts.ForgeCredentials, host contracts.ForgeHost) ([]string, error) {
	token, err := hostToken(ctx, creds, host)
	if err != nil {
		return nil, err
	}
	return gitEnvironment(host, token), nil
}

func hostToken(ctx context.Context, creds contracts.ForgeCredentials, host contracts.ForgeHost) (contracts.ForgeToken, error) {
	if creds == nil {
		creds = unconnected{}
	}
	token, err := creds.Token(ctx, host)
	if errors.Is(err, contracts.ErrForgeNotConnected) {
		return contracts.ForgeToken{}, nil
	}
	return token, err
}

func gitEnvironment(host contracts.ForgeHost, token contracts.ForgeToken) []string {
	env := []string{"GIT_TERMINAL_PROMPT=0"}
	if !token.Valid() {
		return env
	}
	return append(env,
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=http.https://"+host.String()+"/.extraheader",
		"GIT_CONFIG_VALUE_0=Authorization: Basic "+basicAuth(token.Secret()),
	)
}

func basicAuth(secret string) string {
	return base64.StdEncoding.EncodeToString([]byte(tokenUser + ":" + secret))
}

func scrub(out []byte, token contracts.ForgeToken) string {
	if !token.Valid() {
		return redact.Output(out)
	}
	secret := token.Secret()
	masked := strings.NewReplacer(secret, redactedMark, basicAuth(secret), redactedMark).Replace(string(out))
	return redact.Output([]byte(masked))
}
