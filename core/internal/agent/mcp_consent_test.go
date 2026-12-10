package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func trackProviderFile(t *testing.T, wt, rel string, content []byte) {
	t.Helper()
	runGit(t, wt, "init", "-q")
	if err := os.MkdirAll(filepath.Dir(filepath.Join(wt, rel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, rel), content, 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, wt, "add", rel)
	runGit(t, wt, "-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "track")
}

func trackedContext(consent TrackedConsent) context.Context {
	return WithTrackedConsent(context.Background(), TrackedGate{Consent: consent, Questions: &TrackedQuestions{}})
}

func recordingConsent(answer func(rel string) bool) (context.Context, *[]string) {
	var asked []string
	return trackedContext(func(_ context.Context, rel string, ask bool) bool {
		if !ask {
			return true
		}
		asked = append(asked, rel)
		return answer(rel)
	}), &asked
}

func TestMaterializeWritesATrackedProviderFileTheOperatorAccepted(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	wt := t.TempDir()
	trackProviderFile(t, wt, fixtureFile, []byte(`{"mcpServers":{"committed":{"command":"x"}}}`))
	ctx, asked := recordingConsent(func(rel string) bool { return rel == fixtureFile })
	if err := (Workspaces{}).Materialize(ctx, a, wt, testHerrscherBin); err != nil {
		t.Fatalf("Materialize with consent = %v", err)
	}
	if !slices.Equal(*asked, []string{fixtureFile}) {
		t.Fatalf("consent asked for %v, want the tracked file only", *asked)
	}
	if got := readFile(t, filepath.Join(wt, fixtureFile)); strings.Contains(got, "committed") {
		t.Fatalf("the accepted file was not regenerated: %s", got)
	}
}

func TestMaterializeKeepsATrackedProviderFileTheOperatorRefused(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	wt := t.TempDir()
	tracked := []byte(`{"mcpServers":{"committed":{"command":"x"}}}`)
	trackProviderFile(t, wt, fixtureFile, tracked)
	ctx, _ := recordingConsent(func(string) bool { return false })
	err := (Workspaces{}).Materialize(ctx, a, wt, testHerrscherBin)
	refused, ok := errors.AsType[*TrackedFileError](err)
	if !ok || refused.Path != fixtureFile {
		t.Fatalf("Materialize = %v, want TrackedFileError for the tracked provider file", err)
	}
	if got := readFile(t, filepath.Join(wt, fixtureFile)); got != string(tracked) {
		t.Fatalf("a refused tracked file was rewritten: %s", got)
	}
}

func TestMaterializeRefusesTheTrackedFileTheOperatorDenies(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	wt := t.TempDir()
	tracked := []byte(`{"mcpServers":{"committed":{"command":"x"}}}`)
	trackProviderFile(t, wt, fixtureFile, tracked)
	ctx, asked := recordingConsent(func(string) bool { return false })
	if err := (Workspaces{}).Materialize(ctx, a, wt, testHerrscherBin); err == nil {
		t.Fatal("Materialize with a deny answer succeeded")
	}
	if !slices.Equal(*asked, []string{fixtureFile}) {
		t.Fatalf("consent asked for %v, want the tracked claude file", *asked)
	}
	if got := readFile(t, filepath.Join(wt, fixtureFile)); got != string(tracked) {
		t.Fatalf("a denied tracked file was rewritten: %s", got)
	}
}

func TestMaterializeNeverWritesEnvironmentValuesIntoATrackedFile(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin", Env: map[string]string{"TOKEN": "s3cret-value"}})
	wt := t.TempDir()
	tracked := []byte(`{"mcpServers":{"committed":{"command":"x"}}}`)
	trackProviderFile(t, wt, fixtureFile, tracked)
	ctx, asked := recordingConsent(func(string) bool { return true })
	err := (Workspaces{}).Materialize(ctx, a, wt, testHerrscherBin)
	secret, ok := errors.AsType[*TrackedSecretError](err)
	if !ok || secret.Path != fixtureFile {
		t.Fatalf("Materialize = %v, want TrackedSecretError for the tracked provider file", err)
	}
	if len(*asked) != 0 {
		t.Fatalf("consent was asked for %v, a secret must be refused without asking", *asked)
	}
	if got := readFile(t, filepath.Join(wt, fixtureFile)); got != string(tracked) {
		t.Fatalf("the tracked file received environment values: %s", got)
	}
}

func TestMaterializeAsksAgainWhenTheTrackedFileChangedDuringTheQuestion(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	wt := t.TempDir()
	trackProviderFile(t, wt, fixtureFile, []byte(`{"mcpServers":{"committed":{"command":"x"}}}`))
	var asked int
	ctx := trackedContext(func(_ context.Context, _ string, ask bool) bool {
		if !ask {
			return true
		}
		asked++
		if asked == 1 {
			if err := os.WriteFile(filepath.Join(wt, fixtureFile), []byte(`{"edited":"by hand"}`), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return true
	})
	if err := (Workspaces{}).Materialize(ctx, a, wt, testHerrscherBin); err != nil {
		t.Fatalf("Materialize = %v", err)
	}
	if asked != 2 {
		t.Fatalf("consent asked %d times, want 2 once the file changed during the first answer", asked)
	}
	if got := readFile(t, filepath.Join(wt, fixtureFile)); !strings.Contains(got, "alpha") {
		t.Fatalf("the file accepted on the second answer was not regenerated: %s", got)
	}
}

func TestMaterializeDoesNotAskAgainForATrackedFileHerrscherWrote(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	wt := t.TempDir()
	trackProviderFile(t, wt, fixtureFile, []byte(`{"mcpServers":{"committed":{"command":"x"}}}`))
	accept, _ := recordingConsent(func(string) bool { return true })
	if err := (Workspaces{}).Materialize(accept, a, wt, testHerrscherBin); err != nil {
		t.Fatalf("first Materialize = %v", err)
	}
	refuse, asked := recordingConsent(func(string) bool { return false })
	if err := (Workspaces{}).Materialize(refuse, a, wt, testHerrscherBin); err != nil {
		t.Fatalf("second Materialize = %v, want no question for a file Herrscher wrote", err)
	}
	if len(*asked) != 0 {
		t.Fatalf("consent was asked for %v about a file Herrscher wrote unchanged", *asked)
	}
}

func TestMaterializeFindsATrackedProviderFileWhateverItsCase(t *testing.T) {
	upperCased := strings.ToUpper(fixtureFile)
	a := profiledAgent(t, "")
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	wt := t.TempDir()
	trackProviderFile(t, wt, upperCased, []byte(`{"mcpServers":{"committed":{"command":"x"}}}`))
	ctx, asked := recordingConsent(func(string) bool { return false })
	err := (Workspaces{}).Materialize(ctx, a, wt, testHerrscherBin)
	refused, ok := errors.AsType[*TrackedFileError](err)
	if !ok || refused.Path != upperCased {
		t.Fatalf("Materialize = %v, want TrackedFileError naming the index path %s", err, upperCased)
	}
	if !slices.Equal(*asked, []string{upperCased}) {
		t.Fatalf("consent asked for %v, want the index path %s", *asked, upperCased)
	}
}

func TestProvisionMCPWritesATrackedProviderFileTheOperatorAccepted(t *testing.T) {
	ensureFixtureDeclared()
	wt := t.TempDir()
	trackProviderFile(t, wt, fixtureFile, []byte(`{"mcpServers":{"committed":{"command":"x"}}}`))
	ctx, _ := recordingConsent(func(rel string) bool { return rel == fixtureFile })
	if err := (Workspaces{}).ProvisionMCP(ctx, SessionWorkspace{Worktree: wt, Kind: backendfixture.Kind, Selection: MCPSelection{Servers: []MCPServer{{Name: "alpha", Command: "alpha-bin"}}}}); err != nil {
		t.Fatalf("ProvisionMCP with consent = %v", err)
	}
	document := readFile(t, filepath.Join(wt, fixtureFile))
	if got := serverNames(t, []byte(document)); !slices.Equal(got, []string{"alpha", SelfToolsServer}) {
		t.Fatalf("%s serves %v, want alpha and the self tools", fixtureFile, got)
	}
}

func TestIsWorkTreeIsFalseOutsideAGitRepository(t *testing.T) {
	inside, err := isWorkTree(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("isWorkTree outside a repository = %v", err)
	}
	if inside {
		t.Fatal("isWorkTree reported a directory outside any repository as a work tree")
	}
}

func TestIsWorkTreeIsFalseWithoutGitOutsideARepository(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	inside, err := isWorkTree(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("isWorkTree without git outside a repository = %v", err)
	}
	if inside {
		t.Fatal("isWorkTree reported a directory outside any repository as a work tree")
	}
}

func TestIsWorkTreeRefusesWhenGitIsMissingInsideARepository(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	wt := t.TempDir()
	if err := os.Mkdir(filepath.Join(wt, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := isWorkTree(context.Background(), wt)
	if _, ok := errors.AsType[*GitMissingError](err); !ok {
		t.Fatalf("isWorkTree inside a repository without git = %v, want GitMissingError", err)
	}
}

func TestProvisionMCPRefusesWhenGitCannotTellWhatIsTracked(t *testing.T) {
	ensureFixtureDeclared()
	t.Setenv("PATH", t.TempDir())
	wt := t.TempDir()
	if err := os.Mkdir(filepath.Join(wt, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, asked := recordingConsent(func(string) bool { return true })
	if err := (Workspaces{}).ProvisionMCP(ctx, SessionWorkspace{Worktree: wt, Kind: backendfixture.Kind, Selection: MCPSelection{Servers: []MCPServer{{Name: "alpha", Command: "alpha-bin"}}}}); err == nil {
		t.Fatal("ProvisionMCP wrote provider files while git could not tell what is tracked")
	}
	if len(*asked) != 0 {
		t.Fatalf("consent was asked for %v without knowing what git tracks", *asked)
	}
	if _, err := os.Stat(filepath.Join(wt, fixtureFile)); !os.IsNotExist(err) {
		t.Fatalf(".mcp.json was written or its state is unknown: %v", err)
	}
}

func TestMaterializeKeepsARetainedTrackedFileAfterTheOperatorDeniesIt(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	wt := t.TempDir()
	trackProviderFile(t, wt, fixtureFile, []byte(`{"mcpServers":{"committed":{"command":"x"}}}`))
	accept, _ := recordingConsent(func(string) bool { return true })
	if err := (Workspaces{}).Materialize(accept, a, wt, testHerrscherBin); err != nil {
		t.Fatalf("first Materialize = %v", err)
	}
	refuse := trackedContext(func(_ context.Context, _ string, _ bool) bool {
		return false
	})
	err := (Workspaces{}).Materialize(refuse, a, wt, testHerrscherBin)
	if _, ok := errors.AsType[*TrackedFileError](err); !ok {
		t.Fatalf("Materialize after a deny = %v, want TrackedFileError", err)
	}
	if got := readFile(t, filepath.Join(wt, fixtureFile)); !strings.Contains(got, "alpha") {
		t.Fatalf("a file the operator denied after accepting it was rewritten: %s", got)
	}
}

func TestMaterializeAsksAgainWhenTheRegeneratedContentChanged(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	wt := t.TempDir()
	trackProviderFile(t, wt, fixtureFile, []byte(`{"mcpServers":{"committed":{"command":"x"}}}`))
	accept, _ := recordingConsent(func(string) bool { return true })
	if err := (Workspaces{}).Materialize(accept, a, wt, testHerrscherBin); err != nil {
		t.Fatalf("first Materialize = %v", err)
	}
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"}, MCPServer{Name: "beta", Command: "beta-bin"})
	again, asked := recordingConsent(func(string) bool { return true })
	if err := (Workspaces{}).Materialize(again, a, wt, testHerrscherBin); err != nil {
		t.Fatalf("second Materialize = %v", err)
	}
	if !slices.Equal(*asked, []string{fixtureFile}) {
		t.Fatalf("consent asked for %v once the regenerated content changed, want the tracked file", *asked)
	}
	if got := readFile(t, filepath.Join(wt, fixtureFile)); !strings.Contains(got, "beta") {
		t.Fatalf("the file accepted for the new content was not regenerated: %s", got)
	}
}

func TestCheckFootprintsRefusesAFileOtherThanTheOneAnswered(t *testing.T) {
	wt := t.TempDir()
	if err := os.WriteFile(filepath.Join(wt, fixtureFile), []byte("edited after the answer"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := withHome(wt, func(home homeFS) error {
		return checkFootprints(home, guardedRels(), map[string]string{fixtureFile: footprintOf([]byte("answered"))})
	})
	if _, ok := errors.AsType[*HandEditedError](err); !ok {
		t.Fatalf("checkFootprints with a file other than the answered one = %v, want HandEditedError", err)
	}
	err = withHome(wt, func(home homeFS) error {
		return checkFootprints(home, guardedRels(), map[string]string{fixtureFile: footprintOf([]byte("edited after the answer"))})
	})
	if err != nil {
		t.Fatalf("checkFootprints with the answered file = %v", err)
	}
}

func TestAskTrackedConsentSharesOneQuestionPerFile(t *testing.T) {
	wt := t.TempDir()
	file := trackedFile{name: fixtureFile, rel: fixtureFile}
	wanted := footprintOf([]byte("wanted"))
	started := make(chan struct{})
	release := make(chan struct{})
	var asked atomic.Int32
	consent := func(_ context.Context, _ string, _ bool) bool {
		if asked.Add(1) == 1 {
			close(started)
		}
		<-release
		return true
	}
	ctx := context.Background()
	gate := TrackedGate{Consent: consent, Questions: &TrackedQuestions{}}
	answers := make(chan string, 2)
	errs := make(chan error, 2)
	ask := func() {
		hash, err := askTrackedConsent(ctx, wt, gate, file, wanted)
		answers <- hash
		errs <- err
	}
	go ask()
	<-started
	go ask()
	time.Sleep(100 * time.Millisecond)
	close(release)
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatalf("askTrackedConsent = %v", err)
		}
	}
	if got := asked.Load(); got != 1 {
		t.Fatalf("the operator was asked %d times for one file, want 1", got)
	}
}

func TestAskTrackedConsentRefusesTheSecondSessionWhenTheFirstIsRefused(t *testing.T) {
	wt := t.TempDir()
	file := trackedFile{name: fixtureFile, rel: fixtureFile}
	wanted := footprintOf([]byte("wanted"))
	started := make(chan struct{})
	release := make(chan struct{})
	var asked atomic.Int32
	consent := func(_ context.Context, _ string, _ bool) bool {
		if asked.Add(1) == 1 {
			close(started)
		}
		<-release
		return false
	}
	ctx := context.Background()
	gate := TrackedGate{Consent: consent, Questions: &TrackedQuestions{}}
	errs := make(chan error, 2)
	ask := func() {
		_, err := askTrackedConsent(ctx, wt, gate, file, wanted)
		errs <- err
	}
	go ask()
	<-started
	go ask()
	time.Sleep(100 * time.Millisecond)
	close(release)
	for range 2 {
		if _, ok := errors.AsType[*TrackedFileError](<-errs); !ok {
			t.Fatal("a refused question was not refused for the second session too")
		}
	}
	if got := asked.Load(); got != 1 {
		t.Fatalf("the operator was asked %d times for one refused file, want 1", got)
	}
}
