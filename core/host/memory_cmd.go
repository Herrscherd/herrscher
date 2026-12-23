package host

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/skills"
)

const (
	memoryFamily   = "memory"
	memoryResource = contracts.Resource(memoryFamily)
)

func mountMemoryFamily(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) error {
	node, err := memoryFamilyNode(messages, cliMessages, lang, store)
	if err != nil {
		return err
	}
	return mountNative(reg, node)
}

func memoryFamilyNode(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(memoryFamily), contracts.RoleMember,
		contracts.Leaf(name("locate"), contracts.EffectRead, memoryLocateRun(messages, store)).Role(contracts.RoleViewer).
			Param("key", clitext.CmdParamMemoryLocateKey, true),
		contracts.Leaf(name("forget"), contracts.EffectWrite, memoryForgetRun(messages, cliMessages, lang, store)).Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Access(memoryResource).
			Param("key", clitext.CmdParamMemoryLocateKey, true),
		contracts.Leaf(name("record"), contracts.EffectWrite, memoryRecordRun(messages, cliMessages, lang, store)).Access(memoryResource).
			Param("key", clitext.CmdParamMemoryLocateKey, true).
			Param("kind", clitext.CmdParamMemoryRecordKind, true).
			Param("title", clitext.CmdParamMemoryRecordTitle, false).
			Param("body", clitext.CmdParamMemoryRecordBody, false),
		contracts.Leaf(name("list"), contracts.EffectRead, memoryListRun(messages, cliMessages, lang, store)).Role(contracts.RoleViewer).Reach(contracts.UIReachAll()).
			Param("limit", clitext.CmdParamMemoryListLimit, false),
		contracts.Leaf(name("unlink"), contracts.EffectWrite, memoryUnlinkRun(messages, cliMessages, lang, store)).Access(memoryResource).
			Param("from", clitext.CmdParamMemoryUnlinkFrom, true).
			Param("to", clitext.CmdParamMemoryUnlinkTo, true),
		contracts.Leaf(name("search"), contracts.EffectRead, memorySearchRun(messages, cliMessages, lang, store)).Role(contracts.RoleViewer).Reach(contracts.UIReachAll()).
			Param("text", clitext.CmdParamMemorySearchText, true).
			Param("raw", clitext.CmdParamMemorySearchRaw, false).
			Param("limit", clitext.CmdParamMemorySearchLimit, false),
	).Sessions(contracts.SessionAll).Plugins(true)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func addPluginMemoryVerbs(reg *cli.Registry, messages *hostMessages, verbs []contracts.MemoryVerb) error {
	open := reg.Index().OpenFamilies()
	families := strings.Join(slices.Sorted(maps.Keys(open)), ", ")
	cmds := make([]contracts.Cmd, 0, len(verbs))
	var closed []error
	for index := range verbs {
		cmd := memoryVerbCmd(messages, verbs[index])
		if len(cmd.Path) == 0 || !open[cmd.Path[0]] {
			closed = append(closed, &pluginMemoryFamilyError{messages: messages, Path: strings.Join(cmd.Path, " "), Families: families})
			continue
		}
		cmds = append(cmds, cmd)
	}
	return errors.Join(errors.Join(closed...), addContributedVerbs(messages, reg, cmds, open))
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

func withFirstMemory(ctx context.Context, messages *hostMessages, run func(contracts.Memory) (contracts.Result, error)) (contracts.Result, error) {
	mem, err := buildFirstMemory(ctx, messages)
	if err != nil {
		return contracts.Result{}, err
	}
	defer closeRead(mem)
	return run(mem)
}

func memoryLocateRun(messages *hostMessages, store *state.State) cli.Runner {
	return func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
		if err := requireSessionMemoryReader(store, principalOf(cmdCtx)); err != nil {
			return contracts.Result{}, err
		}
		return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
			return locateMemoryNode(cmdCtx, mem, input)
		})
	}
}

type memoryLocation struct {
	contracts.Location
}

func (l memoryLocation) RenderText(_ *clitext.Messages, _ i18n.Language) (string, error) {
	if l.Link != "" {
		return l.Link, nil
	}
	return l.File, nil
}

func locateMemoryNode(ctx context.Context, mem contracts.Memory, input contracts.Input) (contracts.Result, error) {
	loc, ok := mem.(contracts.Locator)
	if !ok {
		return contracts.Result{}, errMemoryLocateUnsupported
	}
	line, err := loc.Locate(ctx, input.Get("key"))
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(memoryLocation{Location: line}), nil
}

func memoryForgetRun(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) cli.Runner {
	return func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
		if err := requireSessionMemoryWriter(store, principalOf(cmdCtx)); err != nil {
			return contracts.Result{}, err
		}
		return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
			return cli.Data(forgetMemoryNode(cmdCtx, cliMessages, lang(), mem, input, store))
		})
	}
}

func forgetMemoryNode(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, mem contracts.Memory, input contracts.Input, store *state.State) (string, error) {
	del, ok := mem.(contracts.Deleter)
	if !ok {
		return "", errMemoryForgetUnsupported
	}
	if err := del.Delete(ctx, input.Get("key")); err != nil {
		return "", err
	}
	logger := slog.Default()
	if err := newMemoryRecalls(memoryRecallsPath(statePathOf(store)), logger).forget(ctx, input.Get("key")); err != nil {
		logger.Error("memory forgotten but its recall count not cleared", "key", input.Get("key"), "err", err)
		return "", errMemoryRecallsNotCleared
	}
	return replyText(cliMessages, lang).Text(clitext.HostMemoryForgotten, clitext.Params{clitext.ParamKey: input.Get("key")}), nil
}

func memoryRecordRun(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) cli.Runner {
	return func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
		if err := requireSessionMemoryWriter(store, principalOf(cmdCtx)); err != nil {
			return contracts.Result{}, err
		}
		return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
			return cli.Data(recordMemoryNode(cmdCtx, cliMessages, lang(), mem, input))
		})
	}
}

func requireSessionMemoryWriter(store *state.State, principal authz.Principal) error {
	return requireSessionMemoryRole(store, principal, state.ProjectRoleWrite)
}

func requireSessionMemoryReader(store *state.State, principal authz.Principal) error {
	return requireSessionMemoryRole(store, principal, state.ProjectRoleRead)
}

func requireSessionMemoryRole(store *state.State, principal authz.Principal, required state.ProjectRole) error {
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
	return projectRoleFault(store.RequireSessionMemoryRole(principal.Session, actor, required))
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

func memoryUnlinkRun(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) cli.Runner {
	return func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
		if err := requireSessionMemoryWriter(store, principalOf(cmdCtx)); err != nil {
			return contracts.Result{}, err
		}
		return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
			if err := mem.Unlink(cmdCtx, input.Get("from"), input.Get("to")); err != nil {
				return contracts.Result{}, err
			}
			return contracts.DataResult(replyText(cliMessages, lang()).Text(clitext.HostMemoryUnlinked, clitext.Params{clitext.ParamFrom: input.Get("from"), clitext.ParamTo: input.Get("to")})), nil
		})
	}
}

const (
	skillFamily     = "skill"
	skillListName   = "list"
	skillParamLimit = "limit"
)

func skillFamilyNode(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource) (contracts.FamilyNode, error) {
	family, err := contracts.ParseName(skillFamily)
	if err != nil {
		return contracts.FamilyNode{}, err
	}
	list, err := contracts.ParseName(skillListName)
	if err != nil {
		return contracts.FamilyNode{}, err
	}
	return contracts.Family(
		family, contracts.RoleViewer,
		contracts.Leaf(list, contracts.EffectRead, func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
			return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
				return skillListingResult(cmdCtx, cliMessages, lang(), mem, input)
			})
		}).Sessions(contracts.SessionReads).Reach(contracts.UIReachAll()).
			Param(skillParamLimit, clitext.CmdParamSkillListLimit, false),
	).Plugins(true), nil
}

const (
	skillOriginLearned   = "learned"
	skillOriginInstalled = "installed"
	skillOriginConfig    = "config"
	skillScopeAgent      = "agent"
	skillScopeProject    = "project"
	skillScopeUser       = "user"
)

type skillRow struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Origin      string   `json:"origin"`
	State       string   `json:"state,omitempty"`
	Approved    bool     `json:"approved"`
	Sharing     string   `json:"sharing,omitempty"`
	Scope       string   `json:"scope"`
	Agents      []string `json:"agents,omitempty"`
	LastSeen    string   `json:"lastSeen,omitempty"`
	Description string   `json:"description,omitempty"`
	Version     string   `json:"version,omitempty"`
	MenuTokens  int      `json:"menuTokens"`
	Path        string   `json:"path,omitempty"`
	Offered     bool     `json:"offered"`
	projectable bool
}

type skillListing struct {
	rows []skillRow
	text string
}

func (l skillListing) MarshalJSON() ([]byte, error) {
	return jsonRows[skillRow](l.rows).MarshalJSON()
}

func (l skillListing) RenderText(_ *clitext.Messages, _ i18n.Language) (string, error) {
	return l.text, nil
}

func skillListingResult(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, mem contracts.Memory, input contracts.Input) (contracts.Result, error) {
	rows, err := skillRowsFromDisk(ctx, mem, input)
	if err != nil {
		return contracts.Result{}, err
	}
	text, err := listSkills(ctx, cliMessages, lang, mem, input)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(skillListing{rows: rows, text: text}), nil
}

func skillRowsOf(ctx context.Context, mem contracts.Memory, cfg *config.Config, input contracts.Input) ([]skillRow, error) {
	hits, err := mem.Search(ctx, skillsQuery(noLimit))
	if err != nil {
		return nil, err
	}
	learned := make([]skillRow, 0, len(hits))
	for _, hit := range hits {
		learned = append(learned, learnedRow(hit))
	}
	var others []skillRow
	for _, installed := range skills.Installed() {
		others = append(others, skillRow{
			Name:        installed.Name,
			Label:       installed.Name,
			Origin:      skillOriginInstalled,
			Scope:       skillScopeUser,
			Description: installed.Description,
			Version:     installed.Version,
			MenuTokens:  skills.MenuTokens(installed.Name, installed.Description),
			Path:        installed.Dir,
		})
	}
	if cfg != nil {
		for _, configured := range skills.Discover(cfg.SkillRoots()) {
			others = append(others, skillRow{
				Name:        configured.Dir,
				Label:       configured.Name,
				Origin:      skillOriginConfig,
				Scope:       skillScopeUser,
				Description: configured.Description,
				Version:     configured.Version,
				MenuTokens:  skills.MenuTokens(configured.Name, configured.Description),
				Path:        configured.Dir,
			})
		}
	}
	markOffered(learned, others, cfg != nil && cfg.SkillsOn())
	if limit := limitOf(input.Get(skillParamLimit), defaultListLimit); len(learned) > limit {
		learned = learned[:limit]
	}
	return append(learned, others...), nil
}

func learnedRow(hit contracts.Node) skillRow {
	label := path.Base(hit.Key)
	description := skills.NormalizeDescription(hit.Title)
	approved := hit.Meta[contracts.MetaApproved] != ""
	scope, agents := learnedScopeOf(hit.Key, approved)
	return skillRow{
		Name:        hit.Key,
		Label:       label,
		Origin:      skillOriginLearned,
		State:       skillStateOf(hit),
		Approved:    approved,
		Sharing:     skillSharingOf(approved),
		Scope:       scope,
		Agents:      agents,
		LastSeen:    hit.Meta[contracts.MetaLastSeen],
		Description: description,
		MenuTokens:  skills.MenuTokens(label, description),
		projectable: bridge.IsProjectedSkill(hit),
	}
}

func skillRowsFromDisk(ctx context.Context, mem contracts.Memory, input contracts.Input) ([]skillRow, error) {
	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		slog.Default().Warn("skill config unreadable; no skill is offered and no configured root is listed", "err", err)
		return skillRowsOf(ctx, mem, nil, input)
	}
	return skillRowsOf(ctx, mem, &cfg, input)
}

func engineRankOf(origin string) int {
	return slices.Index([]string{skillOriginLearned, skillOriginInstalled, skillOriginConfig}, origin)
}

func agentKeyOf(key string) string {
	rest, ok := strings.CutPrefix(key, memoryAgentsPrefix)
	name, _, found := strings.Cut(rest, "/")
	if !ok || !found || name == "" {
		return ""
	}
	return memoryAgentsPrefix + name
}

func markOffered(learned, others []skillRow, enabled bool) {
	if !enabled {
		return
	}
	for _, agent := range agentScopes(learned) {
		for idx := range sessionKept(learned, agent) {
			if agentKeyOf(learned[idx].Name) == agent {
				learned[idx].Offered = true
			}
		}
	}
	shadowed := make(map[string]bool)
	for idx := range sessionKept(learned, "") {
		shadowed[learned[idx].Label] = true
	}
	markOthersOffered(others, shadowed)
}

func agentScopes(learned []skillRow) []string {
	scopes := map[string]bool{"": true}
	for idx := range learned {
		scopes[agentKeyOf(learned[idx].Name)] = true
	}
	return slices.Sorted(maps.Keys(scopes))
}

func sessionKept(learned []skillRow, agent string) map[int]bool {
	var private, shared []int
	for idx := range learned {
		if !learned[idx].projectable {
			continue
		}
		switch owner := agentKeyOf(learned[idx].Name); {
		case agent != "" && owner == agent:
			private = append(private, idx)
		case owner == "":
			shared = append(shared, idx)
		}
	}
	byKey := func(idxs []int) {
		slices.SortFunc(idxs, func(left, right int) int {
			return cmp.Compare(learned[left].Name, learned[right].Name)
		})
	}
	byKey(private)
	byKey(shared)
	kept := make(map[int]bool)
	seen := make(map[string]bool)
	for _, idx := range append(private, shared...) {
		if seen[learned[idx].Label] {
			continue
		}
		seen[learned[idx].Label] = true
		kept[idx] = true
	}
	return kept
}

func markOthersOffered(others []skillRow, shadowed map[string]bool) {
	order := make([]int, len(others))
	for idx := range order {
		order[idx] = idx
	}
	slices.SortStableFunc(order, func(left, right int) int {
		if c := cmp.Compare(engineRankOf(others[left].Origin), engineRankOf(others[right].Origin)); c != 0 {
			return c
		}
		return cmp.Compare(others[left].Name, others[right].Name)
	})
	names := make([]string, len(order))
	for pos, idx := range order {
		names[pos] = others[idx].Label
	}
	kept := skills.Retained(names)
	for pos, idx := range order {
		others[idx].Offered = kept[pos] && !shadowed[others[idx].Label]
	}
}

func skillsQuery(limit int) contracts.Query {
	return contracts.Query{
		Kinds:           []contracts.NodeKind{contracts.KindSkill},
		IncludeArchived: true,
		Limit:           limit,
	}
}

const noLimit = 0

const (
	defaultListLimit   = 50
	defaultSearchLimit = 10
)

func listSkills(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, mem contracts.Memory, input contracts.Input) (string, error) {
	hits, err := mem.Search(ctx, skillsQuery(limitOf(input.Get(skillParamLimit), defaultListLimit)))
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

func learnedScopeOf(key string, approved bool) (string, []string) {
	if approved {
		return skillScopeProject, nil
	}
	return skillScopeAgent, learnedOwnerOf(key)
}

func learnedOwnerOf(key string) []string {
	parts := strings.Split(key, "/")
	if len(parts) != 4 || parts[0] != "agents" || parts[2] != "skills" || parts[1] == "" {
		return nil
	}
	return []string{parts[1]}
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

func memorySearchRun(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) cli.Runner {
	return func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
		if err := requireSessionMemoryReader(store, principalOf(cmdCtx)); err != nil {
			return contracts.Result{}, err
		}
		return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
			return cli.Data(searchMemory(cmdCtx, cliMessages, lang(), mem, input))
		})
	}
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

const (
	memoryParamListLimit = "limit"
	memoryExcerptRunes   = 120
	memoryAgentsPrefix   = "agents/"
	memoryProjectsPrefix = "projects/"
)

type memoryRow struct {
	ID             string `json:"id"`
	Scope          string `json:"scope"`
	Title          string `json:"title"`
	Date           string `json:"date,omitempty"`
	Recalls        *int   `json:"recalls,omitempty"`
	LastRecalledAt string `json:"lastRecalledAt,omitempty"`
}

func memoryListRun(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) cli.Runner {
	return func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
		if err := requireSessionMemoryReader(store, principalOf(cmdCtx)); err != nil {
			return contracts.Result{}, err
		}
		return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
			return listMemoryJSON(cmdCtx, mem, input, store, cliMessages, lang())
		})
	}
}

type memoryListReply struct {
	Memories       []memoryRow `json:"memories"`
	Total          int         `json:"total"`
	Truncated      bool        `json:"truncated"`
	RecallsWarning string      `json:"recallsWarning,omitempty"`
}

func listMemoryJSON(ctx context.Context, mem contracts.Memory, input contracts.Input, store *state.State, cliMessages *clitext.Messages, lang i18n.Language) (contracts.Result, error) {
	hits, err := mem.Search(ctx, contracts.Query{Kinds: memoryKinds()})
	if err != nil {
		return contracts.Result{}, err
	}
	ledger := memoryRecallsPath(statePathOf(store))
	recalled, warning := readRecallsForList(ledger, cliMessages, lang)
	rows := make([]memoryRow, 0, len(hits))
	for _, hit := range hits {
		recalls, last := recalled.recallOf(hit.Key)
		if row, ok := memoryRowOf(hit, recalls, last); ok {
			rows = append(rows, row)
		}
	}
	slices.SortFunc(rows, func(left, right memoryRow) int {
		return cmp.Compare(left.ID, right.ID)
	})
	limit := limitOf(input.Get(memoryParamListLimit), defaultListLimit)
	reply := memoryListReply{
		Memories:       rows[:min(limit, len(rows))],
		Total:          len(rows),
		Truncated:      len(rows) > limit,
		RecallsWarning: warning,
	}
	buf, err := json.Marshal(reply)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(string(buf)), nil
}

func statePathOf(store *state.State) string {
	if store == nil {
		return ""
	}
	return store.Path()
}

func readRecallsForList(ledger string, cliMessages *clitext.Messages, lang i18n.Language) (memoryRecallFile, string) {
	stored, err := readMemoryRecallFile(ledger)
	if err == nil {
		return stored, ""
	}
	slog.Default().Warn("memory recall ledger unreadable: memory list shows no recall counts", "path", ledger, "err", err)
	return memoryRecallFile{}, replyText(cliMessages, lang).Text(clitext.HostFaultMemoryRecallsUnreadable, clitext.Params{clitext.ParamPath: ledger})
}

func memoryRowOf(node contracts.Node, recalls *int, last string) (memoryRow, bool) {
	scope, ok := memoryScopeOf(node.Key)
	if !ok || !memoryKindAllowed(node.Kind) {
		return memoryRow{}, false
	}
	return memoryRow{
		ID:             node.Key,
		Scope:          scope,
		Title:          memoryTitleOf(node),
		Date:           node.Meta[contracts.MetaLastSeen],
		Recalls:        recalls,
		LastRecalledAt: last,
	}, true
}

func memoryScopeOf(key string) (string, bool) {
	switch {
	case strings.HasPrefix(key, memoryAgentsPrefix):
		return skillScopeAgent, true
	case strings.HasPrefix(key, memoryProjectsPrefix):
		return skillScopeProject, true
	}
	return "", false
}

func memoryTitleOf(node contracts.Node) string {
	if node.Title != "" {
		return node.Title
	}
	var excerpt strings.Builder
	runes := 0
	pendingSpace := false
	for _, character := range node.Body {
		if unicode.IsSpace(character) {
			pendingSpace = runes > 0
			continue
		}
		if pendingSpace {
			if runes == memoryExcerptRunes {
				break
			}
			excerpt.WriteRune(' ')
			runes++
			pendingSpace = false
		}
		if runes == memoryExcerptRunes {
			break
		}
		excerpt.WriteRune(character)
		runes++
	}
	return excerpt.String()
}
