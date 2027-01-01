package gitcmd

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
)

type statusView struct {
	Session    string       `json:"session"`
	Branch     string       `json:"branch"`
	Base       string       `json:"base"`
	BaseSource string       `json:"baseSource"`
	Upstream   string       `json:"upstream"`
	Pushed     bool         `json:"pushed"`
	Ahead      int          `json:"ahead"`
	Behind     int          `json:"behind"`
	BaseAhead  int          `json:"baseAhead"`
	BaseBehind int          `json:"baseBehind"`
	Unpushed   []commitView `json:"unpushed"`
}

type commitView struct {
	SHA     string    `json:"sha"`
	Subject string    `json:"subject"`
	Author  string    `json:"author"`
	Date    time.Time `json:"date"`
}

func (c commands) status(ctx context.Context, input command.Input) (contracts.Result, error) {
	name := input.Get(paramName)
	view, err := c.readStatus(ctx, name)
	if err != nil {
		return contracts.Result{}, c.explain(ctx, err, nameParams(name), checkoutPhrases())
	}
	return marshaled(view)
}

func (c commands) readStatus(ctx context.Context, name string) (statusView, error) {
	session, err := sessiongit.Find(c.Sessions, name)
	if err != nil {
		return statusView{}, err
	}
	status, err := sessiongit.Read(ctx, session)
	if err != nil {
		return statusView{}, err
	}
	view := statusView{
		Session: name, Branch: status.Branch, Base: status.Base, BaseSource: baseSource(session),
		Upstream: status.Upstream, Pushed: status.Upstream != "",
		Ahead: status.Ahead, Behind: status.Behind, BaseAhead: status.BaseAhead, BaseBehind: status.BaseBehind,
		Unpushed: make([]commitView, 0, len(status.Unpushed)),
	}
	for _, commit := range status.Unpushed {
		view.Unpushed = append(view.Unpushed, commitView(commit))
	}
	return view, nil
}
