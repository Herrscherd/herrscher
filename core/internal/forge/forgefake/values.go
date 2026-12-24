package forgefake

import (
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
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
func Repo(tb testing.TB) contracts.ForgeRepoRef {
	tb.Helper()
	repo, err := contracts.ParseRepoRef(URL)
	if err != nil {
		tb.Fatal(err)
	}
	return repo
}

// PullRef returns the reference of pull request Number.
func PullRef(tb testing.TB) contracts.PullRequestRef {
	tb.Helper()
	ref, err := contracts.NewPullRequestRef(Repo(tb), Number)
	if err != nil {
		tb.Fatal(err)
	}
	return ref
}

// OpenPull returns pull request Number, open from feat to master.
func OpenPull(tb testing.TB) contracts.PullRequest {
	tb.Helper()
	return contracts.PullRequest{Ref: PullRef(tb), Title: "Titre", URL: "https://forge.example.test/acme/widget/pull/42", Head: "feat", Base: "master", State: contracts.PullRequestOpen}
}

// PullAt returns OpenPull with its head on Commit(digit) and checks as its summary.
func PullAt(tb testing.TB, digit string, checks contracts.ChecksState) contracts.PullRequest {
	tb.Helper()
	pull := OpenPull(tb)
	pull.HeadSHA = Commit(tb, digit)
	pull.Checks = checks
	return pull
}

// Commit returns the commit whose name is digit repeated.
func Commit(tb testing.TB, digit string) contracts.CommitSHA {
	tb.Helper()
	sha, err := contracts.ParseCommitSHA(strings.Repeat(digit, commitSHASize))
	if err != nil {
		tb.Fatal(err)
	}
	return sha
}

// Passing returns a check that ended well.
func Passing(name string) contracts.Check {
	return contracts.Check{Name: name, Status: contracts.CheckCompleted, Conclusion: contracts.ConclusionSuccess}
}

// Failing returns a check that failed, without a job.
func Failing(name string) contracts.Check {
	return contracts.Check{Name: name, Status: contracts.CheckCompleted, Conclusion: contracts.ConclusionFailure}
}

// Pending returns a check still in progress.
func Pending(name string) contracts.Check {
	return contracts.Check{Name: name, Status: contracts.CheckInProgress}
}

// FailingWithJob returns a check that failed in a job whose log can be read.
func FailingWithJob(tb testing.TB, name string) contracts.Check {
	tb.Helper()
	job, err := contracts.NewJobRef(Repo(tb), failedJob)
	if err != nil {
		tb.Fatal(err)
	}
	check := Failing(name)
	check.URL = failedRunURL
	check.Job = &job
	return check
}

// Owner returns the owner of the repository.
func Owner() contracts.ForgeActor {
	return contracts.ForgeActor{Login: "alice", Association: contracts.AssociationOwner}
}

// Member returns a member of the organisation that owns the repository.
func Member(login string) contracts.ForgeActor {
	return contracts.ForgeActor{Login: login, Association: contracts.AssociationMember}
}

// Thread returns the review thread t1, open on main.go, with comments.
func Thread(comments ...contracts.ReviewComment) contracts.ReviewThread {
	return contracts.ReviewThread{ID: "t1", Path: "main.go", Line: threadLine, Comments: comments}
}

// OwnerThread returns Thread with one comment of the owner that asks to rename something.
func OwnerThread() contracts.ReviewThread {
	return Thread(CommentAt(Owner(), "rename this", time.Time{}))
}

// CommentAt returns the comment author wrote at when.
func CommentAt(author contracts.ForgeActor, body string, when time.Time) contracts.ReviewComment {
	return contracts.ReviewComment{Author: author, Body: body, CreatedAt: when}
}
