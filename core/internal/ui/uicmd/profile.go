package uicmd

import (
	"context"
	"encoding/json"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/internal/ui"
)

type profileView struct {
	Revision   string          `json:"revision"`
	Profile    json.RawMessage `json:"profile"`
	Unreadable bool            `json:"unreadable,omitempty"`
}

func viewOfProfile(profile ui.Content) profileView {
	view := profileView{Revision: profile.Revision()}
	if profile.Readable() {
		view.Profile = json.RawMessage(profile)
	} else {
		view.Unreadable = len(profile) > 0
	}
	return view
}

func (c commands) profile(ctx context.Context, input command.Input) (contracts.Result, error) {
	profile, err := c.Profiles.Get(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	if !input.Bool(paramRevision) {
		return contracts.DataResult(string(profile)), nil
	}
	return answer(viewOfProfile(profile))
}

func (c commands) setProfile(ctx context.Context, input command.Input) (contracts.Result, error) {
	profile := ui.Content(input.Get(paramProfile))
	if err := c.Profiles.Set(ctx, profile, expected(input)); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(profile.Revision()), nil
}

func (c commands) resetProfile(ctx context.Context, input command.Input) (contracts.Result, error) {
	return contracts.Result{}, c.Profiles.Reset(ctx, expected(input))
}
