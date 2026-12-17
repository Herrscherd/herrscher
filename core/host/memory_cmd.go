package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/skills"
)

func addMemoryVerbs(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) error {
	{
		var verbs cli.Declared
		verbs.Add(memoryLocateVerb(messages))
		verbs.Add(memoryForgetVerb(messages, cliMessages, lang, store))
		verbs.Add(memoryRecordVerb(messages, cliMessages, lang, store))
		verbs.Add(memoryUnlinkVerb(messages, cliMessages, lang, store))
		return verbs.AddTo(reg)
	}
}

func addPluginMemoryVerbs(reg *cli.Registry, messages *hostMessages, verbs []contracts.MemoryVerb) error {
	open := memoryOpenFamilies()
	cmds := make([]contracts.Cmd, 0, len(verbs))
	var closed []error
	for index := range verbs {
		cmd := memoryVerbCmd(messages, verbs[index])
		if len(cmd.Path) == 0 || !open[cmd.Path[0]] {
			closed = append(closed, &pluginMemoryFamilyError{messages: messages, Path: strings.Join(cmd.Path, " ")})
			continue
		}
		cmds = append(cmds, cmd)
	}
	return errors.Join(errors.Join(closed...), addContributedVerbs(messages, reg, cmds, open))
}

func memoryOpenFamilies() map[string]bool {
	return map[string]bool{"memory": true, "skill": true}
}

func memoryVerbCmd(messages *hostMessages, verb contracts.MemoryVerb) contracts.Cmd {
	cmd := verb.Cmd
	cmd.Run = func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
		return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
			return verb.Run(cmdCtx, mem, input)
		})
	}
	return cmd
}

func addSkillVerbs(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource) error {
	{
		var verbs cli.Declared
		verbs.Add(skillListVerb(messages, cliMessages, lang))
		return verbs.AddTo(reg)
	}
}

func withFirstMemory(ctx context.Context, messages *hostMessages, run func(contracts.Memory) (contracts.Result, error)) (contracts.Result, error) {
	mem, err := buildFirstMemory(ctx, messages)
	if err != nil {
		return contracts.Result{}, err
	}
	defer closeRead(mem)
	return run(mem)
}

func memoryLocateVerb(messages *hostMessages) (contracts.Cmd, error) {
	return contracts.New("memory", "locate").Reads().
		Help(clitext.CmdHelpMemoryLocate).
		Param("key", clitext.CmdParamMemoryLocateKey, true).
		Do(func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
			return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
				return cli.Data(locateMemoryNode(cmdCtx, mem, input))
			})
		})
}

func locateMemoryNode(ctx context.Context, mem contracts.Memory, input contracts.Input) (string, error) {
	loc, ok := mem.(contracts.Locator)
	if !ok {
		return "", errMemoryLocateUnsupported
	}
	line, err := loc.Locate(ctx, input.Get("key"))
	if err != nil {
		return "", err
	}
	if input.JSON {
		b, err := json.Marshal(line)
		return string(b), err
	}
	if line.Link != "" {
		return line.Link, nil
	}
	return line.File, nil
}

func memoryForgetVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.Cmd, error) {
	return contracts.New("memory", "forget").Access("memory", contracts.LevelWrite).
		Help(clitext.CmdHelpMemoryForget).
		Param("key", clitext.CmdParamMemoryLocateKey, true).
		Do(func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
			if err := requireSessionMemoryWriter(store, principalOf(cmdCtx)); err != nil {
				return contracts.Result{}, err
			}
			return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
				return cli.Data(forgetMemoryNode(cmdCtx, cliMessages, lang(), mem, input))
			})
		})
}

func forgetMemoryNode(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, mem contracts.Memory, input contracts.Input) (string, error) {
	del, ok := mem.(contracts.Deleter)
	if !ok {
		return "", errMemoryForgetUnsupported
	}
	if err := del.Delete(ctx, input.Get("key")); err != nil {
		return "", err
	}
	return replyText(cliMessages, lang).Text(clitext.HostMemoryForgotten, clitext.Params{clitext.ParamKey: input.Get("key")}), nil
}

func memoryRecordVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.Cmd, error) {
	return contracts.New("memory", "record").Access("memory", contracts.LevelWrite).
		Help(clitext.CmdHelpMemoryRecord).
		Param("key", clitext.CmdParamMemoryLocateKey, true).
		Param("kind", clitext.CmdParamMemoryRecordKind, true).
		Param("title", clitext.CmdParamMemoryRecordTitle, false).
		Param("body", clitext.CmdParamMemoryRecordBody, false).
		Do(func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
			if err := requireSessionMemoryWriter(store, principalOf(cmdCtx)); err != nil {
				return contracts.Result{}, err
			}
			return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
				return cli.Data(recordMemoryNode(cmdCtx, cliMessages, lang(), mem, input))
			})
		})
}

func requireSessionMemoryWriter(store *state.State, principal authz.Principal) error {
	if store == nil {
		return nil
	}
	actor, err := actorOfPrincipal(store, principal)
	if err != nil {
		return err
	}
	if principal.Session == "" {
		return actor.RequireLinked()
	}
	return projectRoleFault(store.RequireSessionMemoryRole(principal.Session, actor, state.ProjectRoleWrite))
}

func recordMemoryNode(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, mem contracts.Memory, input contracts.Input) (string, error) {
	kind := contracts.NodeKind(input.Get("kind"))
	if !memoryKindAllowed(kind) {
		return "", &UnknownError{Kind: "memory kind", Name: input.Get("kind")}
	}
	node := contracts.Node{
		Key:   input.Get("key"),
		Kind:  kind,
		Title: input.Get("title"),
		Body:  input.Get("body"),
	}
	if err := mem.Record(ctx, node); err != nil {
		return "", err
	}
	return replyText(cliMessages, lang).Text(clitext.HostMemoryRecorded, clitext.Params{clitext.ParamKey: node.Key}), nil
}

func memoryUnlinkVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.Cmd, error) {
	return contracts.New("memory", "unlink").Access("memory", contracts.LevelWrite).
		Help(clitext.CmdHelpMemoryUnlink).
		Param("from", clitext.CmdParamMemoryUnlinkFrom, true).
		Param("to", clitext.CmdParamMemoryUnlinkTo, true).
		Do(func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
			if err := requireSessionMemoryWriter(store, principalOf(cmdCtx)); err != nil {
				return contracts.Result{}, err
			}
			return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
				if err := mem.Unlink(cmdCtx, input.Get("from"), input.Get("to")); err != nil {
					return contracts.Result{}, err
				}
				return contracts.DataResult(replyText(cliMessages, lang()).Text(clitext.HostMemoryUnlinked, clitext.Params{clitext.ParamFrom: input.Get("from"), clitext.ParamTo: input.Get("to")})), nil
			})
		})
}

func skillListVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource) (contracts.Cmd, error) {
	return contracts.New("skill", "list").Reads().Reach(contracts.UIReachAll()).
		Help(clitext.CmdHelpSkillList).
		Param("limit", clitext.CmdParamSkillListLimit, false).
		Do(func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
			return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
				if input.JSON {
					return listSkillsJSON(cmdCtx, mem, input)
				}
				return cli.Data(listSkills(cmdCtx, cliMessages, lang(), mem, input))
			})
		})
}

const (
	skillOriginLearned   = "learned"
	skillOriginInstalled = "installed"
)

type skillRow struct {
	Name        string `json:"name"`
	Origin      string `json:"origin"`
	State       string `json:"state,omitempty"`
	Approved    bool   `json:"approved"`
	LastSeen    string `json:"lastSeen,omitempty"`
	Description string `json:"description,omitempty"`
	Path        string `json:"path,omitempty"`
}

func listSkillsJSON(ctx context.Context, mem contracts.Memory, input contracts.Input) (contracts.Result, error) {
	hits, err := mem.Search(ctx, skillsQuery(input))
	if err != nil {
		return contracts.Result{}, err
	}
	rows := make([]skillRow, 0, len(hits))
	for _, hit := range hits {
		rows = append(rows, skillRow{
			Name:     hit.Key,
			Origin:   skillOriginLearned,
			State:    skillStateOf(hit),
			Approved: hit.Meta[contracts.MetaApproved] != "",
			LastSeen: hit.Meta[contracts.MetaLastSeen],
		})
	}
	for _, installed := range skills.Installed() {
		rows = append(rows, skillRow{
			Name:        installed.Name,
			Origin:      skillOriginInstalled,
			Description: installed.Description,
			Path:        installed.Dir,
		})
	}
	return jsonDataResult(rows)
}

func skillsQuery(input contracts.Input) contracts.Query {
	return contracts.Query{
		Kinds:           []contracts.NodeKind{contracts.KindSkill},
		IncludeArchived: true,
		Limit:           limitOf(input.Get("limit"), defaultListLimit),
	}
}

const (
	defaultListLimit   = 50
	defaultSearchLimit = 10
)

func listSkills(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, mem contracts.Memory, input contracts.Input) (string, error) {
	hits, err := mem.Search(ctx, skillsQuery(input))
	if err != nil {
		return "", err
	}
	if len(hits) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostMemorySkillsNone, nil), nil
	}
	var body strings.Builder
	for _, n := range hits {
		fmt.Fprintf(&body, "%s\t%s\t%s\t%s\n", n.Key, skillStateOf(n), skillSharingOf(n.Meta[contracts.MetaApproved] != ""), replyText(cliMessages, lang).Text(clitext.HostMemorySkillLastUsed, clitext.Params{clitext.ParamWhen: lastSeenOf(n)}))
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

func skillStateOf(n contracts.Node) string {
	if value := n.Meta[contracts.MetaState]; value != "" {
		return value
	}
	return contracts.StateActive
}

func skillSharingOf(approved bool) string {
	if approved {
		return "approved"
	}
	return "private"
}

func lastSeenOf(n contracts.Node) string {
	if lastSeen := n.Meta[contracts.MetaLastSeen]; lastSeen != "" {
		return lastSeen
	}
	return "never"
}

func memorySearchVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource) (contracts.Cmd, error) {
	return contracts.New("memory", "search").Reads().Reach(contracts.UIReachAll()).
		Help(clitext.CmdHelpMemorySearch).
		Param("text", clitext.CmdParamMemorySearchText, true).
		Param("raw", clitext.CmdParamMemorySearchRaw, false).
		Param("limit", clitext.CmdParamMemorySearchLimit, false).
		Do(func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
			return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
				return cli.Data(searchMemory(cmdCtx, cliMessages, lang(), mem, input))
			})
		})
}

func searchMemory(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, mem contracts.Memory, input contracts.Input) (string, error) {
	hits, err := mem.Search(ctx, contracts.Query{
		Text:       input.Get("text"),
		Ranked:     true,
		Limit:      limitOf(input.Get("limit"), defaultSearchLimit),
		IncludeRaw: input.Bool("raw"),
	})
	if err != nil {
		return "", err
	}
	if len(hits) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostMemorySearchNone, nil), nil
	}
	var body strings.Builder
	for _, n := range hits {
		fmt.Fprintf(&body, "%s\t[%s]\t%s\n", n.Key, n.Kind, n.Title)
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

func limitOf(raw string, fallback int) int {
	if v, err := strconv.Atoi(raw); err == nil && v > 0 {
		return v
	}
	return fallback
}

func whoamiVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.Cmd, error) {
	return contracts.New("whoami").Reads().
		Help(clitext.CmdHelpIdentity).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(whoamiDaemonOut(ctx, cliMessages, lang(), in.JSON, store))
		})
}

func commandsVerb(cliMessages *clitext.Messages, lang languageSource, reg *cli.Registry) (contracts.Cmd, error) {
	return contracts.New("commands").Reads().
		Help(clitext.CmdHelpCommands).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			if input.JSON {
				specs, specsErr := reg.Specs(lang())
				if specsErr != nil {
					slog.Warn("command help texts not fully rendered", "err", specsErr)
				}
				raw, marshalErr := json.Marshal(commandSpecsJSON(specs))
				return contracts.DataResult(string(raw)), marshalErr
			}
			help, helpErr := reg.Help(lang())
			if helpErr == nil {
				return contracts.DataResult(help), nil
			}
			warning, renderErr := cliMessages.For(lang()).Render(clitext.CmdHelpCommandsWarning, nil)
			if renderErr != nil {
				return contracts.Result{}, renderErr
			}
			return contracts.DataResult(help + "\n" + warning + cliMessages.CauseDetail(lang(), helpErr)), nil
		})
}

type paramJSON struct {
	Name          string `json:"Name"`
	Help          string `json:"Help"`
	Required      bool   `json:"Required"`
	ValueRequired bool   `json:"ValueRequired"`
}

type commandSpecJSON struct {
	Path         []string    `json:"path"`
	Help         string      `json:"help,omitempty"`
	Params       []paramJSON `json:"params,omitempty"`
	Tool         bool        `json:"tool,omitempty"`
	BoundSeconds int64       `json:"bound_seconds"`
}

func commandSpecsJSON(specs []cli.Spec) []commandSpecJSON {
	out := make([]commandSpecJSON, 0, len(specs))
	for _, spec := range specs {
		params := make([]paramJSON, 0, len(spec.Params))
		for _, p := range spec.Params {
			params = append(params, paramJSON{Name: p.Name, Help: p.Help, Required: p.Required, ValueRequired: p.ValueRequired})
		}
		out = append(out, commandSpecJSON{Path: spec.Path, Help: spec.Help, Params: params, Tool: spec.Tool, BoundSeconds: int64(spec.Bound / time.Second)})
	}
	return out
}
