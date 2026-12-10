package forge

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forgetest"
)

const testToken = "zqtk_testsecret123"

func basicTestHeader() string {
	return base64.StdEncoding.EncodeToString([]byte("x-access-token:" + testToken))
}

type fakeForge struct {
	contracts.Forge

	pages   map[contracts.PageCursor]contracts.Page[contracts.ForgeRepo]
	err     error
	cursors []contracts.PageCursor
	pageFn  func(cursor contracts.PageCursor) (contracts.Page[contracts.ForgeRepo], error)
}

func (f *fakeForge) Repositories(_ context.Context, page contracts.PageRequest) (contracts.Page[contracts.ForgeRepo], error) {
	if err := page.Validate(); err != nil {
		return contracts.Page[contracts.ForgeRepo]{}, err
	}
	f.cursors = append(f.cursors, page.Cursor)
	if f.err != nil {
		return contracts.Page[contracts.ForgeRepo]{}, f.err
	}
	if f.pageFn != nil {
		return f.pageFn(page.Cursor)
	}
	return f.pages[page.Cursor], nil
}

type fakeCreds struct {
	secret string
	err    error
	zero   bool
}

func (c fakeCreds) Token(context.Context, contracts.ForgeHost) (contracts.ForgeToken, error) {
	if c.err != nil {
		return contracts.ForgeToken{}, c.err
	}
	if c.zero {
		return contracts.ForgeToken{}, nil
	}
	return contracts.NewForgeToken(c.secret, "octo", contracts.TokenSourceSaved)
}

func (fakeCreds) Invalidate(context.Context, contracts.ForgeHost) {}

type runCall struct {
	dir  string
	env  []string
	name string
	args []string
}

type fakeRunner struct {
	calls []runCall
	out   []byte
	err   error
}

func (r *fakeRunner) run(_ context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	r.calls = append(r.calls, runCall{dir: dir, env: env, name: name, args: args})
	return r.out, r.err
}

func mustHost(t *testing.T) contracts.ForgeHost {
	t.Helper()
	host, err := contracts.ParseForgeHost("forge.example.test")
	if err != nil {
		t.Fatal(err)
	}
	return host
}

func testClient(t *testing.T, creds contracts.ForgeCredentials, open openForge, r runner) *Client {
	t.Helper()
	return newClient(creds, mustHost(t), open, r)
}

func listedRepo(t *testing.T, repoText string) contracts.ForgeRepo {
	t.Helper()
	ref, err := contracts.ParseRepoRef(repoText)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := contracts.NewForgeRepo(ref.Host(), contracts.ForgeRepoFields{Repo: ref, CloneURL: "https://" + repoText + ".git", Description: "d"})
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func openWith(forge contracts.Forge) openForge {
	return func(context.Context, contracts.ForgeHost) (contracts.Forge, error) { return forge, nil }
}

func TestListReadsEveryPageInOrder(t *testing.T) {
	forge := &fakeForge{pages: map[contracts.PageCursor]contracts.Page[contracts.ForgeRepo]{
		"":   {Items: []contracts.ForgeRepo{listedRepo(t, "forge.example.test/a/one")}, Next: "p2"},
		"p2": {Items: []contracts.ForgeRepo{listedRepo(t, "forge.example.test/a/two")}, Next: "p3"},
		"p3": {Items: []contracts.ForgeRepo{listedRepo(t, "forge.example.test/b/three")}},
	}}
	client := testClient(t, fakeCreds{}, openWith(forge), &fakeRunner{})

	repos, err := client.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range repos {
		names = append(names, r.FullName)
	}
	if !slices.Equal(names, []string{"a/one", "a/two", "b/three"}) {
		t.Fatalf("names = %v", names)
	}
	if !slices.Equal(forge.cursors, []contracts.PageCursor{"", "p2", "p3"}) {
		t.Fatalf("cursors = %v", forge.cursors)
	}
	if repos[0].Desc != "d" || repos[0].CloneURL != "https://forge.example.test/a/one.git" {
		t.Fatalf("mapped repo = %+v", repos[0])
	}
}

func TestListStopsAtThePageBound(t *testing.T) {
	forge := &fakeForge{pageFn: func(cursor contracts.PageCursor) (contracts.Page[contracts.ForgeRepo], error) {
		return contracts.Page[contracts.ForgeRepo]{Next: cursor + "x"}, nil
	}}
	client := testClient(t, fakeCreds{}, openWith(forge), &fakeRunner{})

	_, err := client.List(context.Background())
	if !errors.Is(err, ErrTooManyPages) {
		t.Fatalf("err = %v, want ErrTooManyPages", err)
	}
	if len(forge.cursors) != MaxPages {
		t.Fatalf("pages fetched = %d, want %d", len(forge.cursors), MaxPages)
	}
}

func TestCollectPagesJoinsEveryPageInOrder(t *testing.T) {
	pages := map[contracts.PageCursor]contracts.Page[string]{
		"":   {Items: []string{"a", "b"}, Next: "p2"},
		"p2": {Items: []string{"c"}},
	}
	items, err := CollectPages(context.Background(), func(_ context.Context, page contracts.PageRequest) (contracts.Page[string], error) {
		return pages[page.Cursor], nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(items, []string{"a", "b", "c"}) {
		t.Fatalf("items = %v, want a b c", items)
	}
}

func TestCollectPagesStopsWithTheSentinelAtTheBound(t *testing.T) {
	fetched := 0
	_, err := CollectPages(context.Background(), func(_ context.Context, page contracts.PageRequest) (contracts.Page[int], error) {
		fetched++
		return contracts.Page[int]{Items: []int{fetched}, Next: page.Cursor + "x"}, nil
	})
	if !errors.Is(err, ErrTooManyPages) {
		t.Fatalf("err = %v, want ErrTooManyPages", err)
	}
	if fetched != MaxPages {
		t.Fatalf("pages fetched = %d, want %d", fetched, MaxPages)
	}
}

func TestGitEnvironmentCarriesTheTokenOnlyInConfigValues(t *testing.T) {
	env, err := GitEnvironment(context.Background(), fakeCreds{secret: testToken}, mustHost(t))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=http.https://forge.example.test/.extraheader",
		"GIT_CONFIG_VALUE_0=Authorization: Basic " + basicTestHeader(),
	}
	if !slices.Equal(env, want) {
		t.Fatalf("env = %q, want %q", env, want)
	}
}

func TestGitEnvironmentWithoutCredentialHoldsNoToken(t *testing.T) {
	for _, creds := range []contracts.ForgeCredentials{nil, fakeCreds{err: contracts.ErrForgeNotConnected}, fakeCreds{zero: true}} {
		env, err := GitEnvironment(context.Background(), creds, mustHost(t))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(env, []string{"GIT_TERMINAL_PROMPT=0"}) {
			t.Fatalf("env = %q, want only GIT_TERMINAL_PROMPT=0", env)
		}
	}
}

func TestGitEnvironmentReturnsAnUnexpectedCredentialError(t *testing.T) {
	boom := errors.New("keyring locked")
	_, err := GitEnvironment(context.Background(), fakeCreds{err: boom}, mustHost(t))
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the credential error", err)
	}
}

func TestListReturnsAPageError(t *testing.T) {
	boom := errors.New("forge down")
	forge := &fakeForge{pageFn: func(contracts.PageCursor) (contracts.Page[contracts.ForgeRepo], error) {
		return contracts.Page[contracts.ForgeRepo]{}, boom
	}}
	client := testClient(t, fakeCreds{}, openWith(forge), &fakeRunner{})

	_, err := client.List(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the page error", err)
	}
}

func TestListWithoutCredentialListsNothing(t *testing.T) {
	forge := &fakeForge{err: contracts.ErrForgeNotConnected}
	client := testClient(t, fakeCreds{}, openWith(forge), &fakeRunner{})

	repos, err := client.List(context.Background())
	if err != nil || len(repos) != 0 {
		t.Fatalf("List = %v, %v; want no repositories and no error", repos, err)
	}
}

func TestListPassesTheContractsListingCheck(t *testing.T) {
	forge := &fakeForge{pages: map[contracts.PageCursor]contracts.Page[contracts.ForgeRepo]{
		"":   {Items: []contracts.ForgeRepo{listedRepo(t, "forge.example.test/a/one")}, Next: "p2"},
		"p2": {Items: []contracts.ForgeRepo{listedRepo(t, "forge.example.test/a/two")}},
	}}
	forgetest.CheckListsRepositories(t, forge, mustHost(t))
}

func TestCloneOwnerNameTokenOnlyInEnvironment(t *testing.T) {
	runner := &fakeRunner{}
	client := testClient(t, fakeCreds{secret: testToken}, nil, runner)

	dir, err := client.Clone(context.Background(), "owner/repo", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	call := runner.calls[0]
	if filepath.Base(dir) != "repo" {
		t.Fatalf("dir = %q", dir)
	}
	if !slices.Equal(call.args, []string{"clone", "--", "https://forge.example.test/owner/repo.git", dir}) {
		t.Fatalf("argv = %v", call.args)
	}
	assertNoSecret(t, call.args, call.dir)
	if !slices.Contains(call.env, "GIT_CONFIG_VALUE_0=Authorization: Basic "+basicTestHeader()) {
		t.Fatalf("env misses the basic auth header: %v", call.env)
	}
	if !slices.Contains(call.env, "GIT_CONFIG_KEY_0=http.https://forge.example.test/.extraheader") || !slices.Contains(call.env, "GIT_TERMINAL_PROMPT=0") {
		t.Fatalf("env = %v", call.env)
	}
}

func TestCloneRefusesBeforeAnyGitCommand(t *testing.T) {
	cases := map[string]string{
		"ssh://forge.example.test/owner/repo":    "ssh URL without the git user",
		"https://forge.example.test/owner/repo?": "query",
		"https://forge.example.test/owner/..":    "dot-dot name",
		"owner/-repo":                            "leading dash",
		"owner/repo.git/..":                      "dot-dot segment after the suffix",
		"forge.example.test/owner/repo":          "host-prefixed bare path",
		"owner/repo\n":                           "control character",
		"":                                       "empty",
		"git@-oProxyCommand=x:p/q":               "dash-led intranet host, scp form",
		"https://-x/p":                           "dash-led intranet host, https form",
		"ssh://-oProxy@intranet/g/p":             "dash-led user of an intranet host",
		"https://intranet/g/..":                  "dot-dot name on an intranet host",
		"https://intranet/g/-p":                  "leading dash name on an intranet host",
		"https://intranet/g/p.git?x=1":           "query on an intranet host",
		"https://forge.example.test/owner":       "forge host without a repository name",
		"git@other.example.test:onlyone":         "dotted host without a repository name",
	}
	for spec, why := range cases {
		t.Run(why, func(t *testing.T) {
			runner := &fakeRunner{}
			client := testClient(t, fakeCreds{secret: testToken}, nil, runner)
			if _, err := client.Clone(context.Background(), spec, t.TempDir()); !errors.Is(err, ErrRepoSpec) {
				t.Fatalf("Clone(%q) err = %v, want ErrRepoSpec", spec, err)
			}
			if len(runner.calls) != 0 {
				t.Fatalf("git ran for %q", spec)
			}
		})
	}
}

func TestCloneRefusedIntranetSpecNeverShowsItsUserinfo(t *testing.T) {
	runner := &fakeRunner{}
	client := testClient(t, fakeCreds{secret: testToken}, nil, runner)

	_, err := client.Clone(context.Background(), "ssh://git:hunter2@intranet/g/-p", t.TempDir())
	if !errors.Is(err, ErrRepoSpec) {
		t.Fatalf("err = %v, want ErrRepoSpec", err)
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("error leaks the userinfo: %v", err)
	}
	if len(runner.calls) != 0 {
		t.Fatal("git ran for a refused spec")
	}
}

func TestDisplaySpecKeepsHostAndPathButNeverTheSecret(t *testing.T) {
	cases := []struct {
		name   string
		spec   string
		want   string
		secret string
	}{
		{"scp with git user", "git@other.example.test:group/project.git", "[redacted]@other.example.test:group/project.git", ""},
		{"scp with user:secret", "token:hunter2@forge.example.test:owner/repo.git", "[redacted]@forge.example.test:owner/repo.git", "hunter2"},
		{"scp password containing an at sign", "token:ho@cret@host:p/q", "[redacted]@host:p/q", "cret"},
		{"scp dash-led host", "git@-oProxyCommand=x:p/q", "[redacted]@-oProxyCommand=x:p/q", ""},
		{"URL with user:password", "https://deploy:hunter2@other.example.test/group/project.git", "https://other.example.test/group/project.git", "hunter2"},
		{"URL without userinfo", "https://other.example.test/group/project.git", "https://other.example.test/group/project.git", ""},
		{"owner/name", "owner/name", "owner/name", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := displaySpec(tc.spec)
			if got != tc.want {
				t.Fatalf("displaySpec(%q) = %q, want %q", tc.spec, got, tc.want)
			}
			if tc.secret != "" && strings.Contains(got, tc.secret) {
				t.Fatalf("displaySpec(%q) = %q leaks %q", tc.spec, got, tc.secret)
			}
		})
	}
}

func TestCloneAcceptsSSHFormsWithoutToken(t *testing.T) {
	cases := map[string]string{
		"git@forge.example.test:owner/repo.git":       "scp form",
		"ssh://git@forge.example.test/owner/repo.git": "ssh URL",
	}
	for spec, why := range cases {
		t.Run(why, func(t *testing.T) {
			runner := &fakeRunner{}
			client := testClient(t, fakeCreds{secret: testToken}, nil, runner)
			workspace := t.TempDir()
			dir, err := client.Clone(context.Background(), spec, workspace)
			if err != nil {
				t.Fatal(err)
			}
			call := runner.calls[0]
			if dir != filepath.Join(workspace, "repo") || !slices.Equal(call.args, []string{"clone", "--", spec, dir}) {
				t.Fatalf("dir = %q, argv = %v", dir, call.args)
			}
			assertAnonymous(t, call.env)
		})
	}
}

func TestCloneIntranetHostWithoutDotClonesAnonymously(t *testing.T) {
	cases := map[string]string{
		"git@intranet:group/p.git":        "scp form",
		"ssh://git@intranet/group/p.git":  "ssh URL",
		"https://intranet/g/p.git":        "https URL",
		"ssh://git@intranet:2222/g/p.git": "ssh URL with a port",
	}
	for spec, why := range cases {
		t.Run(why, func(t *testing.T) {
			runner := &fakeRunner{}
			client := testClient(t, fakeCreds{secret: testToken}, nil, runner)
			workspace := t.TempDir()
			dir, err := client.Clone(context.Background(), spec, workspace)
			if err != nil {
				t.Fatal(err)
			}
			if len(runner.calls) != 1 {
				t.Fatalf("calls = %d, want one git clone", len(runner.calls))
			}
			call := runner.calls[0]
			if call.name != "git" || dir != filepath.Join(workspace, "p") || !slices.Equal(call.args, []string{"clone", "--", spec, dir}) {
				t.Fatalf("command = %q, dir = %q, argv = %v", call.name, dir, call.args)
			}
			if !slices.Equal(call.env, []string{"GIT_TERMINAL_PROMPT=0"}) {
				t.Fatalf("env = %v, want only GIT_TERMINAL_PROMPT=0", call.env)
			}
			assertAnonymous(t, call.env)
		})
	}
}

func TestCloneHttpsForgeWithoutConnectionIsAnonymous(t *testing.T) {
	runner := &fakeRunner{}
	client := testClient(t, fakeCreds{err: contracts.ErrForgeNotConnected}, nil, runner)

	dir, err := client.Clone(context.Background(), "https://forge.example.test/owner/repo.git", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	call := runner.calls[0]
	if !slices.Equal(call.args, []string{"clone", "--", "https://forge.example.test/owner/repo.git", dir}) {
		t.Fatalf("argv = %v", call.args)
	}
	assertAnonymous(t, call.env)
}

func TestCloneOwnerNameWithoutConnectionIsAnonymous(t *testing.T) {
	runner := &fakeRunner{}
	client := testClient(t, fakeCreds{err: contracts.ErrForgeNotConnected}, nil, runner)

	if _, err := client.Clone(context.Background(), "owner/repo", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if runner.calls[0].name != "git" {
		t.Fatalf("command = %q, want git", runner.calls[0].name)
	}
	assertAnonymous(t, runner.calls[0].env)
}

func TestCloneZeroTokenIsAnonymous(t *testing.T) {
	runner := &fakeRunner{}
	client := testClient(t, fakeCreds{zero: true}, nil, runner)

	if _, err := client.Clone(context.Background(), "https://forge.example.test/owner/repo.git", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	assertAnonymous(t, runner.calls[0].env)
}

func TestCloneTokenNeverGoesToAnotherHost(t *testing.T) {
	cases := map[string]string{
		"https://selfhosted.example.test/owner/repo": "self-hosted forge host",
		"https://other.example.test/owner/repo.git":  "other forge host",
		"https://forge.example.test.evil.test/o/r":   "lookalike host",
	}
	for spec, why := range cases {
		t.Run(why, func(t *testing.T) {
			runner := &fakeRunner{}
			client := testClient(t, fakeCreds{secret: testToken}, nil, runner)

			if _, err := client.Clone(context.Background(), spec, t.TempDir()); err != nil {
				t.Fatal(err)
			}
			call := runner.calls[0]
			assertAnonymous(t, call.env)
			assertNoSecret(t, call.args, call.dir)
		})
	}
}

func TestCloneForgeCredentialFailureStopsBeforeGit(t *testing.T) {
	boom := errors.New("credential store unreadable")
	runner := &fakeRunner{}
	client := testClient(t, fakeCreds{err: boom}, nil, runner)

	_, err := client.Clone(context.Background(), "https://forge.example.test/owner/repo.git", t.TempDir())
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the credential error", err)
	}
	if len(runner.calls) != 0 {
		t.Fatal("git ran after a credential failure")
	}
}

func TestCloneZeroTokenNeverSendsAuthHeader(t *testing.T) {
	runner := &fakeRunner{}
	client := testClient(t, fakeCreds{zero: true, secret: testToken}, nil, runner)

	if _, err := client.Clone(context.Background(), "owner/repo", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	assertAnonymous(t, runner.calls[0].env)
}

func TestCloneHttpsURLClonesTheNamedRepository(t *testing.T) {
	runner := &fakeRunner{}
	client := testClient(t, fakeCreds{secret: testToken}, nil, runner)
	workspace := t.TempDir()

	dir, err := client.Clone(context.Background(), "https://forge.example.test/owner/repo.git", workspace)
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(workspace, "repo") || !slices.Contains(runner.calls[0].args, "https://forge.example.test/owner/repo.git") {
		t.Fatalf("dir = %q, argv = %v", dir, runner.calls[0].args)
	}
}

func TestCloneErrorNeverCarriesTheToken(t *testing.T) {
	leaking := []byte("fatal: unable to access: Authorization: Basic " + testToken + " refused")
	runner := &fakeRunner{out: leaking, err: errors.New("exit status 128")}
	client := testClient(t, fakeCreds{secret: testToken}, nil, runner)

	_, err := client.Clone(context.Background(), "owner/repo", t.TempDir())
	if err == nil {
		t.Fatal("expected a clone error")
	}
	if strings.Contains(err.Error(), testToken) {
		t.Fatalf("error leaks the token: %v", err)
	}
}

func TestCloneErrorNeverCarriesTheBasicAuthHeader(t *testing.T) {
	leaking := []byte("fatal: header " + basicTestHeader() + " refused")
	runner := &fakeRunner{out: leaking, err: errors.New("exit status 128")}
	client := testClient(t, fakeCreds{secret: testToken}, nil, runner)

	_, err := client.Clone(context.Background(), "owner/repo", t.TempDir())
	if err == nil {
		t.Fatal("expected a clone error")
	}
	if strings.Contains(err.Error(), basicTestHeader()) || strings.Contains(err.Error(), testToken) {
		t.Fatalf("error leaks the credential: %v", err)
	}
}

func TestCloneExistingTargetIsReturnedWithoutReadingTheCredential(t *testing.T) {
	workspace := t.TempDir()
	if err := os.Mkdir(filepath.Join(workspace, "repo"), 0o755); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{}
	client := testClient(t, fakeCreds{err: errors.New("credential store unreadable")}, nil, runner)

	dir, err := client.Clone(context.Background(), "owner/repo", workspace)
	if err != nil || dir != filepath.Join(workspace, "repo") {
		t.Fatalf("Clone = %q, %v", dir, err)
	}
	if len(runner.calls) != 0 {
		t.Fatal("git ran for an existing target")
	}
}

func TestCloneIgnoresAnInheritedConfigCountAndCarriesTheToken(t *testing.T) {
	t.Setenv("GIT_CONFIG_COUNT", "9223372036854775807")
	runner := &fakeRunner{}
	client := testClient(t, fakeCreds{secret: testToken}, nil, runner)

	if _, err := client.Clone(context.Background(), "owner/repo", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	env := runner.calls[0].env
	for _, want := range []string{
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=http.https://forge.example.test/.extraheader",
		"GIT_CONFIG_VALUE_0=Authorization: Basic " + basicTestHeader(),
	} {
		if !slices.Contains(env, want) {
			t.Fatalf("env misses %q: %v", want, env)
		}
	}
}

func TestCloneErrorNeverCarriesUserinfoFromAnInvalidSpec(t *testing.T) {
	const secret = "SUPERSECRET"
	cases := []string{
		"https://x-access-token:" + secret + "@forge.example.test/owner/repo.git/..",
		"https://x-access-token:" + secret + "@forge.example.test/owner/repo?token=" + secret,
		"ssh://x-access-token:" + secret + "@forge.example.test/owner/repo\n",
		"https://x-access-token:" + secret + "@gith\nub.com/owner/repo",
		"x-access-token:" + secret + "@forge.example.test/owner/repo",
	}
	for _, spec := range cases {
		t.Run(spec, func(t *testing.T) {
			runner := &fakeRunner{}
			client := testClient(t, fakeCreds{secret: testToken}, nil, runner)

			_, err := client.Clone(context.Background(), spec, t.TempDir())
			if !errors.Is(err, ErrRepoSpec) {
				t.Fatalf("err = %v, want ErrRepoSpec", err)
			}
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("error leaks the userinfo: %v", err)
			}
			if len(runner.calls) != 0 {
				t.Fatal("git ran for an invalid spec")
			}
		})
	}
}

func TestCloneSSHFormsOnAnyHostAreAnonymous(t *testing.T) {
	cases := map[string]string{
		"git@hosted.example.test:group/project.git":           "hosted scp form",
		"git@other.example.test:group/project.git":            "self-hosted scp form",
		"ssh://git@other.example.test:2222/group/project.git": "self-hosted ssh URL with a port",
		"git@10.0.0.5:group/project.git":                      "self-hosted scp form on an address",
	}
	for spec, why := range cases {
		t.Run(why, func(t *testing.T) {
			runner := &fakeRunner{}
			client := testClient(t, fakeCreds{secret: testToken}, nil, runner)
			workspace := t.TempDir()

			dir, err := client.Clone(context.Background(), spec, workspace)
			if err != nil {
				t.Fatal(err)
			}
			call := runner.calls[0]
			if call.name != "git" || dir != filepath.Join(workspace, "project") || !slices.Equal(call.args, []string{"clone", "--", spec, dir}) {
				t.Fatalf("command = %s %v, dir = %q", call.name, call.args, dir)
			}
			assertAnonymous(t, call.env)
			assertNoSecret(t, call.args, call.dir)
		})
	}
}

func TestListedRepoSpecClonesFromTheForgeWithToken(t *testing.T) {
	forge := &fakeForge{pages: map[contracts.PageCursor]contracts.Page[contracts.ForgeRepo]{
		"": {Items: []contracts.ForgeRepo{listedRepo(t, "forge.example.test/a/one")}},
	}}
	runner := &fakeRunner{}
	client := testClient(t, fakeCreds{secret: testToken}, openWith(forge), runner)
	repos, err := client.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if repos[0].Spec() != "a/one" {
		t.Fatalf("Spec() = %q, want a/one", repos[0].Spec())
	}
	workspace := t.TempDir()

	dir, err := client.Clone(context.Background(), repos[0].Spec(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	call := runner.calls[0]
	if dir != filepath.Join(workspace, "one") || !slices.Equal(call.args, []string{"clone", "--", "https://forge.example.test/a/one.git", dir}) {
		t.Fatalf("dir = %q, argv = %v", dir, call.args)
	}
	if !slices.Contains(call.env, "GIT_CONFIG_VALUE_0=Authorization: Basic "+basicTestHeader()) {
		t.Fatalf("clone misses the token header: %v", call.env)
	}
}

func TestNewWithoutCredentialsHoldsNoToken(t *testing.T) {
	client := New(nil, mustHost(t))

	_, err := client.creds.Token(context.Background(), mustHost(t))
	if !errors.Is(err, contracts.ErrForgeNotConnected) {
		t.Fatalf("Token err = %v, want ErrForgeNotConnected", err)
	}
}

func TestListFailsWhenTheForgeCannotBeOpened(t *testing.T) {
	boom := fmt.Errorf("plugin: %w", contracts.ErrInvalidForgeHost)
	client := testClient(t, fakeCreds{}, func(context.Context, contracts.ForgeHost) (contracts.Forge, error) { return nil, boom }, &fakeRunner{})

	if _, err := client.List(context.Background()); !errors.Is(err, contracts.ErrInvalidForgeHost) {
		t.Fatalf("err = %v", err)
	}
}

func assertNoSecret(t *testing.T, args []string, dir string) {
	t.Helper()
	for _, arg := range args {
		if strings.Contains(arg, testToken) {
			t.Fatalf("token on argv: %q", arg)
		}
	}
	if strings.Contains(dir, testToken) {
		t.Fatal("token in working directory")
	}
}

func assertAnonymous(t *testing.T, env []string) {
	t.Helper()
	for _, entry := range env {
		if strings.HasPrefix(entry, "GIT_CONFIG_") || strings.Contains(entry, basicTestHeader()) || strings.Contains(entry, testToken) {
			t.Fatalf("anonymous clone carries a credential: %v", env)
		}
	}
}
