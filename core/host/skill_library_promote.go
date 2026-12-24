package host

import (
	"context"
	"log/slog"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
)

const skillParamAs = "as"

func (v skillLibraryVerbs) promote(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	key := cli.FirstOperand("", input.Rest)
	if key == "" {
		return contracts.Result{}, v.messages.Failure(i18n.English, nil, clitext.HostFaultSkillKeyMissing, nil)
	}
	actor, err := skillWriterOf(ctx, v.messages, v.store)
	if err != nil {
		return contracts.Result{}, err
	}
	owner, err := skillOwnerOf(v.messages, v.store, actor, input.Get(skillParamOwner))
	if err != nil {
		return contracts.Result{}, err
	}
	return withFirstMemory(ctx, v.messages, func(mem contracts.Memory) (contracts.Result, error) {
		return v.promoteFrom(ctx, mem, actor, owner, key, input)
	})
}

func (v skillLibraryVerbs) promoteFrom(ctx context.Context, mem contracts.Memory, actor authz.Actor, owner skilllibrary.Owner, key string, input contracts.Input) (contracts.Result, error) {
	subgraph, err := mem.Recall(ctx, key, 0)
	if err != nil {
		return contracts.Result{}, v.unreadableKey(actor, key, err)
	}
	node := subgraph.Root
	name := strings.TrimSpace(input.Get(skillParamAs))
	if name == "" {
		name = key[strings.LastIndex(key, "/")+1:]
	}
	if refusal := v.promotable(node, key, name); refusal != nil {
		return contracts.Result{}, refusal
	}
	body, ok := bridge.RenderSkill(name, node)
	if !ok {
		return contracts.Result{}, v.messages.Failure(i18n.English, nil, clitext.HostFaultSkillPromoteInactive, clitext.Params{clitext.ParamKey: key})
	}
	author, err := skilllibrary.NewAuthor(actor.Person)
	if err != nil {
		return contracts.Result{}, v.failure(ctx, name, 0, err)
	}
	spec := skilllibrary.Spec{Name: name, Owner: owner, Source: skilllibrary.SourceLearned}
	promoted, notices, err := skillLibraryOf(v.store).Create(ctx, spec, author, bodyFS(body), input.Get(skillParamNote), skillCreatePermit(v.store, actor))
	if err != nil {
		return contracts.Result{}, v.failure(ctx, name, 0, err)
	}
	view := skillWriteView{Name: name, Owner: skillOwnerLabel(v.store, promoted.Owner()), Version: promoted.Current().Number, Findings: findingViews(notices)}
	return v.written(v.lang(), clitext.HostSkillLibPromoted, clitext.Params{clitext.ParamName: name, clitext.ParamVersion: view.Version, clitext.ParamKey: key}, view), nil
}

func (v skillLibraryVerbs) unreadableKey(actor authz.Actor, key string, cause error) error {
	params := clitext.Params{clitext.ParamKey: key}
	if !actor.IsLocal() {
		slog.Default().Warn("the memory gave no entry for the key to promote", "key", key, "err", cause)
		return v.messages.Failure(i18n.English, nil, clitext.HostFaultSkillKeyUnknown, params)
	}
	return v.messages.CausedFailure(i18n.English, cause, clitext.HostFaultSkillKeyUnknown, params)
}

func (v skillLibraryVerbs) promotable(node contracts.Node, key, name string) error {
	switch {
	case node.Kind != contracts.KindSkill:
		return v.messages.Failure(i18n.English, nil, clitext.HostFaultSkillPromoteNotSkill, clitext.Params{clitext.ParamKey: key})
	case node.Meta[contracts.MetaState] == contracts.StateArchived:
		return v.messages.Failure(i18n.English, nil, clitext.HostFaultSkillPromoteArchived, clitext.Params{clitext.ParamKey: key})
	case strings.TrimSpace(node.Body) == "":
		return v.messages.Failure(i18n.English, nil, clitext.HostFaultSkillPromoteEmpty, clitext.Params{clitext.ParamKey: key})
	case !bridge.UsableSkillName(name):
		return v.messages.Failure(i18n.English, nil, clitext.HostFaultSkillPromoteName, clitext.Params{clitext.ParamName: name})
	}
	return nil
}
