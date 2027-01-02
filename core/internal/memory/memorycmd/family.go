// Package memorycmd declares the memory commands: it reads their arguments, asks the memory backend and the domain, and renders what they answer.
package memorycmd

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	contractsmemory "github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/memory"
)

// FamilyName is the word every memory command starts with.
const FamilyName = "memory"

const (
	verbForget = "forget"
	verbList   = "list"
	verbLocate = "locate"
	verbRecall = "recall"
	verbRecord = "record"
	verbSearch = "search"
	verbShow   = "show"
	verbUnlink = "unlink"
)

const (
	paramBody         = "body"
	paramBudgetTokens = "budget-tokens"
	paramFrom         = "from"
	paramItems        = "items"
	paramKey          = "key"
	paramKind         = "kind"
	paramLimit        = "limit"
	paramRaw          = "raw"
	paramText         = "text"
	paramTitle        = "title"
	paramTo           = "to"
)

const (
	resource    = contracts.Resource(FamilyName)
	searchLimit = 10
)

// Needs is everything the memory commands are built from. Language is the language of the operator. Lend opens the memory for one command and closes it after. MayRead and MayWrite refuse a caller the memory of its session is closed to. LedgerPath is where the warning about unreadable recall counts sends the operator. Settings holds the host recall settings, Ledger reads the recall counts and RecallFloor is the smallest budget in tokens the recall settings accept.
type Needs struct {
	Messages    *clitext.Messages
	Language    func() i18n.Language
	Lend        plugin.MemoryLender
	MayRead     func(ctx context.Context) error
	MayWrite    func(ctx context.Context) error
	Shelf       *memory.Shelf
	LedgerPath  string
	Settings    memory.SettingsStore
	Ledger      func() (memory.Counts, error)
	RecallFloor int
}

type commands struct {
	Needs
}

type verb func(ctx context.Context, held contractsmemory.Memory, input command.Input) (contracts.Result, error)

// Mount adds the memory commands built from needs to reg.
func Mount(reg *cli.Registry, needs Needs) error {
	node, err := family(needs)
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func family(needs Needs) (command.FamilyNode, error) {
	verbs := commands{Needs: needs}
	var failures []error
	reads := func(name string, run verb) command.LeafNode {
		return command.Leaf(cli.TreeName(name, &failures), contracts.EffectRead, verbs.lent(needs.MayRead, run)).Role(contracts.RoleViewer)
	}
	writes := func(name string, run verb) command.LeafNode {
		return command.Leaf(cli.TreeName(name, &failures), contracts.EffectWrite, verbs.lent(needs.MayWrite, run)).Access(resource)
	}
	node := command.Family(
		cli.TreeName(FamilyName, &failures), contracts.RoleMember,
		reads(verbLocate, verbs.locate).
			Param(paramKey, clitext.CmdParamMemoryLocateKey, true),
		writes(verbForget, verbs.forget).Role(contracts.RoleOperator).Sessions(command.SessionAsks).
			Param(paramKey, clitext.CmdParamMemoryLocateKey, true),
		writes(verbRecord, verbs.record).
			Param(paramKey, clitext.CmdParamMemoryLocateKey, true).
			Param(paramKind, clitext.CmdParamMemoryRecordKind, true).
			Param(paramTitle, clitext.CmdParamMemoryRecordTitle, false).
			Param(paramBody, clitext.CmdParamMemoryRecordBody, false),
		reads(verbList, verbs.list).Reach(contracts.UIReachAll()).
			Param(paramLimit, clitext.CmdParamMemoryListLimit, false),
		command.Leaf(cli.TreeName(verbRecall, &failures), contracts.EffectAdmin, verbs.recallSettings).Role(contracts.RoleOperator).Access(resource).Sessions(command.SessionNever).
			Param(paramItems, clitext.CmdParamMemoryRecallItems, false).
			Param(paramBudgetTokens, clitext.CmdParamMemoryRecallBudgetTokens, false),
		writes(verbUnlink, verbs.unlink).
			Param(paramFrom, clitext.CmdParamMemoryUnlinkFrom, true).
			Param(paramTo, clitext.CmdParamMemoryUnlinkTo, true),
		reads(verbSearch, verbs.search).Core(true).Reach(contracts.UIReachAll()).
			Param(paramText, clitext.CmdParamMemorySearchText, true).
			Param(paramRaw, clitext.CmdParamMemorySearchRaw, false).
			Param(paramLimit, clitext.CmdParamMemorySearchLimit, false),
		reads(verbShow, verbs.show).Core(true).Reach(contracts.UIReachAll()).
			Param(paramKey, clitext.CmdParamMemoryLocateKey, true),
	).Sessions(command.SessionAll).Daemon(command.DaemonIfRunning).Reconciled(false).Plugins(true)
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (c commands) lent(admit func(ctx context.Context) error, run verb) cli.Runner {
	return func(ctx context.Context, input command.Input) (contracts.Result, error) {
		if err := admit(ctx); err != nil {
			return contracts.Result{}, err
		}
		return c.Lend(ctx, func(held contractsmemory.Memory) (contracts.Result, error) {
			return run(ctx, held, input)
		})
	}
}

func (c commands) said(key clitext.Key, params clitext.Params) contracts.Result {
	return contracts.DataResult(c.Messages.For(c.Language()).Text(key, params))
}
