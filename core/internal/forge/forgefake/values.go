package forgefake

import (
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
)

// URL is the remote of the repository the fixtures live in, and Number the number of their pull
// request.
const (
	URL    = "https://forge.example.test/acme/widget.git"
	Number = 42
)

const (
	failedRunURL  = "https://forge.example.test/acme/widget/actions/runs/1"
	failedJob     = 9
	commitSHASize = 40
	threadLine    = 4
)

// Repo returns the repository URL names.
func Repo(tb testing.TB) forge.RepoRef {
	tb.Helper()
	repo, err := forge.ParseRepoRef(URL)
	if err != nil {
		tb.Fatal(err)
	}
	return repo
}

// PullRef returns the reference of pull request Number.
func PullRef(tb testing.TB) forge.PullRequestRef {
	tb.Helper()
	ref, err := forge.NewPullRequestRef(Repo(tb), Number)
	if err != nil {
		tb.Fatal(err)
	}
	return ref
}

// OpenPull returns pull request Number, open from feat to master.
func OpenPull(tb testing.TB) forge.PullRequest {
	tb.Helper()
	return forge.PullRequest{Ref: PullRef(tb), Title: "Titre", URL: "https://forge.example.test/acme/widget/pull/42", Head: "feat", Base: "master", State: contracts.PullRequestOpen}
}

// PullAt returns OpenPull with its head on Commit(digit) and checks as its summary.
func PullAt(tb testing.TB, digit string, checks contracts.ChecksState) forge.PullRequest {
	tb.Helper()
	pull := OpenPull(tb)
	pull.HeadSHA = Commit(tb, digit)
	pull.Checks = checks
	return pull
}

// Commit returns the commit whose name is digit repeated.
func Commit(tb testing.TB, digit string) forge.CommitSHA {
	tb.Helper()
	sha, err := forge.ParseCommitSHA(strings.Repeat(digit, commitSHASize))
	if err != nil {
		tb.Fatal(err)
	}
	return sha
}

// Passing returns a check that ended well.
func Passing(name string) forge.Check {
	return forge.Check{Name: name, Status: forge.CheckCompleted, Conclusion: forge.ConclusionSuccess}
}

// Failing returns a check that failed, without a job.
func Failing(name string) forge.Check {
	return forge.Check{Name: name, Status: forge.CheckCompleted, Conclusion: forge.ConclusionFailure}
}

// Pending returns a check still in progress.
func Pending(name string) forge.Check {
	return forge.Check{Name: name, Status: forge.CheckInProgress}
}

// FailingWithJob returns a check that failed in a job whose log can be read.
func FailingWithJob(tb testing.TB, name string) forge.Check {
	tb.Helper()
	job, err := forge.NewJobRef(Repo(tb), failedJob)
	if err != nil {
		tb.Fatal(err)
	}
	check := Failing(name)
	check.URL = failedRunURL
	check.Job = &job
	return check
}

// Owner returns the owner of the repository.
func Owner() forge.Actor {
	return forge.Actor{Login: "alice", Association: forge.AssociationOwner}
}

// Member returns a member of the organisation that owns the repository.
func Member(login string) forge.Actor {
	return forge.Actor{Login: login, Association: forge.AssociationMember}
}

// Thread returns the review thread t1, open on main.go, with comments.
func Thread(comments ...forge.ReviewComment) forge.ReviewThread {
	return forge.ReviewThread{ID: "t1", Path: "main.go", Line: threadLine, Comments: comments}
}

// OwnerThread returns Thread with one comment of the owner that asks to rename something.
func OwnerThread() forge.ReviewThread {
	return Thread(CommentAt(Owner(), "rename this", time.Time{}))
}

// CommentAt returns the comment author wrote at when.
func CommentAt(author forge.Actor, body string, when time.Time) forge.ReviewComment {
	return forge.ReviewComment{Author: author, Body: body, CreatedAt: when}
}
