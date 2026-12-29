// Package forgefake gives tests a forge that answers from memory, and the pull request, checks
// and comments it answers with.
package forgefake

import (
	"context"
	"strconv"
	"time"

	"github.com/Herrscherd/herrscher-contracts/forge"
)

// Login is the login the fake forge is connected under.
const Login = "herrscher"

// Fake is a forge that answers from its fields and keeps what it is asked to write. BlockChecks
// holds the reading of checks until it is closed, HideReplies keeps the replies out of the
// threads until Reveal, and ReplySkew shifts the date the forge gives them.
type Fake struct {
	forge.Forge

	Pull    forge.PullRequest
	PullErr error

	Opened  []forge.PullRequestDraft
	OpenErr error

	CheckPages  [][]forge.Check
	ChecksErr   error
	CheckCalls  int
	BlockChecks chan struct{}

	Log       []byte
	LogErr    error
	LogLimits []int

	ThreadPages [][]forge.ReviewThread
	Replies     []string
	ReplyErr    error
	ReplySkew   time.Duration
	HideReplies bool
	withheld    []withheldReply

	ConnErr error
	NoLogin bool
}

type withheldReply struct {
	thread  string
	comment forge.ReviewComment
}

// Connection answers as Login, unless ConnErr or NoLogin is set.
func (f *Fake) Connection(context.Context) (forge.Connection, error) {
	if f.ConnErr != nil {
		return forge.Connection{}, f.ConnErr
	}
	if f.NoLogin {
		return forge.Connection{}, nil
	}
	return forge.Connection{Login: Login}, nil
}

// OpenPullRequest keeps draft in Opened, then answers OpenErr or Pull.
func (f *Fake) OpenPullRequest(_ context.Context, draft forge.PullRequestDraft) (forge.PullRequest, error) {
	f.Opened = append(f.Opened, draft)
	if f.OpenErr != nil {
		return forge.PullRequest{}, f.OpenErr
	}
	return f.Pull, nil
}

// PullRequest answers PullErr, or Pull under ref.
func (f *Fake) PullRequest(_ context.Context, ref forge.PullRequestRef, _ forge.Revision) (forge.PullRequest, error) {
	if f.PullErr != nil {
		return forge.PullRequest{}, f.PullErr
	}
	pull := f.Pull
	pull.Ref = ref
	return pull, nil
}

// Checks counts the call, waits for BlockChecks when it is set, then answers a page of CheckPages.
func (f *Fake) Checks(ctx context.Context, _ forge.RepoRef, _ forge.CommitSHA, page forge.PageRequest) (forge.Page[forge.Check], error) {
	f.CheckCalls++
	if f.BlockChecks != nil {
		select {
		case <-f.BlockChecks:
		case <-ctx.Done():
			return forge.Page[forge.Check]{}, ctx.Err()
		}
	}
	if f.ChecksErr != nil {
		return forge.Page[forge.Check]{}, f.ChecksErr
	}
	return PageAt(f.CheckPages, page.Cursor), nil
}

// JobLog keeps the asked size in LogLimits and answers Log and LogErr.
func (f *Fake) JobLog(_ context.Context, _ forge.JobRef, maxBytes int) ([]byte, error) {
	f.LogLimits = append(f.LogLimits, maxBytes)
	return f.Log, f.LogErr
}

// ReviewThreads answers a page of ThreadPages.
func (f *Fake) ReviewThreads(_ context.Context, _ forge.PullRequestRef, page forge.PageRequest) (forge.Page[forge.ReviewThread], error) {
	return PageAt(f.ThreadPages, page.Cursor), nil
}

// ReplyToThread keeps body in Replies and adds it to the thread as a comment of Login, unless
// ReplyErr is set.
func (f *Fake) ReplyToThread(_ context.Context, thread forge.ThreadRef, body string) error {
	if f.ReplyErr != nil {
		return f.ReplyErr
	}
	f.Replies = append(f.Replies, body)
	comment := CommentAt(Member(Login), body, time.Now().Add(f.ReplySkew))
	if f.HideReplies {
		f.withheld = append(f.withheld, withheldReply{thread: thread.ID(), comment: comment})
		return nil
	}
	f.addComment(thread.ID(), comment)
	return nil
}

// Reveal shows the replies held back by HideReplies in their threads.
func (f *Fake) Reveal() {
	for _, reply := range f.withheld {
		f.addComment(reply.thread, reply.comment)
	}
	f.withheld = nil
}

func (f *Fake) addComment(threadID string, comment forge.ReviewComment) {
	for page := range f.ThreadPages {
		for index := range f.ThreadPages[page] {
			if f.ThreadPages[page][index].ID == threadID {
				f.ThreadPages[page][index].Comments = append(f.ThreadPages[page][index].Comments, comment)
			}
		}
	}
}

// Issues answers no issue.
func (f *Fake) Issues(context.Context, forge.RepoRef, forge.IssueQuery, forge.PageRequest) (forge.Page[forge.Issue], error) {
	return forge.Page[forge.Issue]{}, nil
}

// Issue answers an empty issue.
func (f *Fake) Issue(context.Context, forge.IssueRef) (forge.Issue, error) {
	return forge.Issue{}, nil
}

// OpenIssue accepts any draft and answers an empty issue.
func (f *Fake) OpenIssue(context.Context, forge.IssueDraft) (forge.Issue, error) {
	return forge.Issue{}, nil
}

// CommentOnIssue accepts any comment.
func (f *Fake) CommentOnIssue(context.Context, forge.IssueRef, string) error {
	return nil
}

// PageAt returns the page of pages that cursor names, with the cursor of the next one.
func PageAt[item any](pages [][]item, cursor forge.PageCursor) forge.Page[item] {
	index := 0
	if cursor != "" {
		parsed, err := strconv.Atoi(string(cursor))
		if err != nil {
			return forge.Page[item]{}
		}
		index = parsed
	}
	if index >= len(pages) {
		return forge.Page[item]{}
	}
	var next forge.PageCursor
	if index+1 < len(pages) {
		next = forge.PageCursor(strconv.Itoa(index + 1))
	}
	return forge.Page[item]{Items: pages[index], Next: next}
}
