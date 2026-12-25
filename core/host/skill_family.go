package host

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"path"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/skills"
)

const (
	skillFamily     = "skill"
	skillListName   = "list"
	skillParamLimit = "limit"
)

func skillFamilyNode(messages *clitext.Messages, lang languageSource, store *state.State, extra ...contracts.Command) (contracts.FamilyNode, error) {
	family, err := contracts.ParseName(skillFamily)
	if err != nil {
		return contracts.FamilyNode{}, err
	}
	list, err := contracts.ParseName(skillListName)
	if err != nil {
		return contracts.FamilyNode{}, err
	}
	listLeaf := contracts.Leaf(list, contracts.EffectRead, func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
		return withFirstMemory(cmdCtx, messages, func(mem contracts.Memory) (contracts.Result, error) {
			return skillListingResult(cmdCtx, messages, lang(), mem, input, store)
		})
	}).Core(true).Sessions(contracts.SessionReads).Reach(contracts.UIReachAll()).
		Param(skillParamLimit, clitext.CmdParamSkillListLimit, false)
	commands := append([]contracts.Command{listLeaf}, extra...)
	return contracts.Family(family, contracts.RoleViewer, commands...).Plugins(true), nil
}

const (
	skillOriginLearned   = "learned"
	skillOriginInstalled = "installed"
	skillOriginConfig    = "config"
	skillScopeAgent      = "agent"
	skillScopeProject    = "project"
	skillScopeUser       = "user"
	skillScopeOrg        = "org"
)

type skillRow struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Origin      string   `json:"origin"`
	State       string   `json:"state,omitempty"`
	Unreadable  bool     `json:"unreadable,omitempty"`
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
	Owner       string   `json:"owner,omitempty"`
	Source      string   `json:"source,omitempty"`
	projectable bool
}

func skillListingResult(ctx context.Context, messages *clitext.Messages, lang i18n.Language, mem contracts.Memory, input contracts.Input, store *state.State) (contracts.Result, error) {
	cfg := loadSkillConfig()
	hits, err := mem.Search(ctx, skillsQuery(noLimit))
	if err != nil {
		return contracts.Result{}, err
	}
	limit := cli.Limit(input, skillParamLimit, cli.ListLimit)
	library, err := librarySkillsFor(ctx, store)
	if err != nil {
		return contracts.Result{}, skillStorageError(messages, "", err)
	}
	rows := append(skillRowsFrom(hits, cfg, limit), library.rows...)
	rows = append(rows, library.unreadableRows()...)
	return cli.Rendered(cli.Rows(rows), func(*clitext.Messages, i18n.Language) (string, error) {
		return skillsTextWithLibrary(messages, lang, hits, limit, library), nil
	}), nil
}

func skillRowsOf(ctx context.Context, mem contracts.Memory, cfg *config.Config, input contracts.Input) ([]skillRow, error) {
	hits, err := mem.Search(ctx, skillsQuery(noLimit))
	if err != nil {
		return nil, err
	}
	return skillRowsFrom(hits, cfg, cli.Limit(input, skillParamLimit, cli.ListLimit)), nil
}

func skillRowsFrom(hits []contracts.Node, cfg *config.Config, limit int) []skillRow {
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
	if len(learned) > limit {
		learned = learned[:limit]
	}
	return append(learned, others...)
}

func loadSkillConfig() *config.Config {
	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		slog.Default().Warn("skill config unreadable; no skill is offered and no configured root is listed", "err", err)
		return nil
	}
	return &cfg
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

func engineRankOf(origin string) int {
	return slices.Index([]string{skillOriginLearned, skillOriginInstalled, skillOriginConfig}, origin)
}

func agentKeyOf(key string) string {
	rest, ok := strings.CutPrefix(key, memory.AgentPrefix)
	name, _, found := strings.Cut(rest, "/")
	if !ok || !found || name == "" {
		return ""
	}
	return memory.AgentPrefix + name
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

func skillsText(messages *clitext.Messages, lang i18n.Language, hits []contracts.Node, limit int) string {
	if len(hits) > limit {
		hits = hits[:limit]
	}
	if len(hits) == 0 {
		return messages.For(lang).Text(clitext.HostMemorySkillsNone, nil)
	}
	var body strings.Builder
	for _, n := range hits {
		fmt.Fprintf(&body, "%s\t%s\t%s\t%s\n", n.Key, skillStateOf(n), skillSharingOf(n.Meta[contracts.MetaApproved] != ""), messages.For(lang).Text(clitext.HostMemorySkillLastUsed, clitext.Params{clitext.ParamWhen: lastSeenOf(n)}))
	}
	return strings.TrimRight(body.String(), "\n")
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

func statePathOf(store *state.State) string {
	if store == nil {
		return ""
	}
	return store.Path()
}
