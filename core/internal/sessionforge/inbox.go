package sessionforge

import (
	"cmp"
	"context"
	"log/slog"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

// Waiting is an open pull request of a session, with whether only a person can move it on and whether the connected account opened it.
type Waiting struct {
	Session    Session
	AwaitsUser bool
	Mine       *bool
}

// Inbox lists the open pull requests of the visible sessions, those awaiting the user first.
func (d *Desk) Inbox(ctx context.Context, visible func(session string) bool) []Waiting {
	waiting := []Waiting{}
	bounded, cancel := context.WithTimeout(ctx, d.needs.AccountLimit)
	defer cancel()
	reads := accountReads{desk: d, logins: make(map[contractsforge.RepoRef]string)}
	sessions := d.needs.Store.ForgeSessions()
	for index := range sessions {
		sess := sessions[index]
		if sess.PullRequest.Number == 0 || sess.PullRequest.State != contracts.PullRequestOpen || !visible(sess.Name) {
			continue
		}
		waiting = append(waiting, Waiting{
			Session:    sess,
			AwaitsUser: awaitsUser(sess.PullRequest, sess.Reviewers),
			Mine:       mineOf(sess.PullRequest, reads.connectedLogin(ctx, bounded, sess)),
		})
	}
	slices.SortStableFunc(waiting, compareWaiting)
	return waiting
}

type accountReads struct {
	desk   *Desk
	logins map[contractsforge.RepoRef]string
}

func (r accountReads) connectedLogin(ctx, bounded context.Context, sess Session) string {
	if sess.Remote {
		return ""
	}
	tree, err := r.desk.workTree(sess)
	if err != nil {
		slog.Warn("connected account not read, mine left absent", "session", sess.Name, "err", err)
		return ""
	}
	repo, err := tree.verifiedOrigin(ctx)
	if err != nil {
		slog.Warn("connected account not read, mine left absent", "session", sess.Name, "err", err)
		return ""
	}
	if login, seen := r.logins[repo]; seen {
		return login
	}
	login := r.desk.readConnectedLogin(bounded, repo)
	r.logins[repo] = login
	return login
}

func (d *Desk) readConnectedLogin(ctx context.Context, repo contractsforge.RepoRef) string {
	if err := ctx.Err(); err != nil {
		slog.Warn("connected account not read, mine left absent", "repo", repo.String(), "err", err)
		return ""
	}
	credentials, err := d.needs.Credentials(ctx, repo, contracts.EffectRead)
	if err != nil {
		slog.Warn("connected account not read, mine left absent", "repo", repo.String(), "err", err)
		return ""
	}
	client, err := d.needs.Open(ctx, repo.Host(), credentials)
	if err != nil {
		slog.Warn("connected account not read, mine left absent", "repo", repo.String(), "err", err)
		return ""
	}
	return connectionLogin(ctx, client)
}

func connectionLogin(ctx context.Context, client contractsforge.Forge) string {
	connection, err := client.Connection(ctx)
	if err != nil {
		slog.Warn("connected account not read, mine left absent", "err", err)
		return ""
	}
	return connection.Login
}

func mineOf(record forge.PullRequestRecord, viewer string) *bool {
	if viewer == "" || record.Author == "" {
		return nil
	}
	mine := SameAccount(record.Author, viewer)
	return &mine
}

func compareWaiting(left, right Waiting) int {
	if left.AwaitsUser != right.AwaitsUser {
		if left.AwaitsUser {
			return -1
		}
		return 1
	}
	return cmp.Compare(left.Session.Name, right.Session.Name)
}

func awaitsUser(record forge.PullRequestRecord, reviewers forge.PullRequestReviewers) bool {
	if record.Review.HoldsBack(record.HeadSHA) || record.Draft || record.Merge != contractsforge.MergeStateClean {
		return false
	}
	return reviewers.CurrentFor(record.Revision) && !reviewers.ChangesRequested() && !reviewers.StaleApprovalOnly()
}
