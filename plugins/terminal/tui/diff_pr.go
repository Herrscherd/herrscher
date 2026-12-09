package tui

import (
	"context"
	"errors"
	"time"

	"github.com/Herrscherd/herrscher/core/health"
)

const (
	prOpenLimit   = 2 * time.Minute
	commitPRLimit = gitCallLimit + prCallLimit + prOpenLimit
)

type dispatchReply struct {
	out string
	err error
}

func dispatchWithin(ctx context.Context, backend Backend, args []string) (string, error) {
	replies := make(chan dispatchReply, 1)
	go func() {
		out, err := backend.Dispatch(args)
		replies <- dispatchReply{out: out, err: err}
	}()
	select {
	case reply := <-replies:
		return reply.out, reply.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func requireForge(ctx context.Context, backend Backend, trans translator) error {
	out, err := dispatchWithin(ctx, backend, []string{verbHealth})
	if err != nil {
		return err
	}
	snapshot, err := health.Decode([]byte(out))
	if err != nil {
		return err
	}
	seen := false
	for index := range snapshot.Checks {
		check := &snapshot.Checks[index]
		if check.Group != health.GroupForge {
			continue
		}
		seen = true
		if err := forgeRefusal(check, trans, time.Now()); err != nil {
			return err
		}
	}
	if !seen {
		return missingForgeRefusal(trans)
	}
	return nil
}

func openPullRequest(parent context.Context, backend Backend, trans translator, sha, session, subject, body, base string, limit time.Duration) diffActionMsg {
	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()
	out, err := dispatchWithin(ctx, backend, sessionPROpenArgs(session, subject, body, base))
	if errors.Is(err, context.DeadlineExceeded) {
		return diffActionMsg{notice: trans.t("tui.diffpanel.pr_timed_out", map[string]any{tplArgSha: sha}), bad: true}
	}
	if err != nil {
		return diffActionMsg{notice: trans.t("tui.diffpanel.pr_failed", map[string]any{tplArgSha: sha, tplArgReason: localizedReason(trans, err)}), bad: true}
	}
	return diffActionMsg{notice: trans.t("tui.diffpanel.pr_opened", map[string]any{tplArgSha: sha, tplArgResult: out})}
}

func sessionPROpenArgs(session, title, body, base string) []string {
	return []string{sessionVerb, "pr", "open", "--name", session, "--title", title, "--body", body, "--base", base}
}
