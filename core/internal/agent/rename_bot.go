package agent

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/slug"
)

// TokenVault is the daemon vault as a rename moves bot tokens in it. Keys lists its variables, Values reads the named ones it holds, and Exchange applies the moves in one commit.
type TokenVault interface {
	Keys(ctx context.Context) ([]string, error)
	Values(ctx context.Context, keys []string) (map[string]string, error)
	Exchange(ctx context.Context, moves []KeyMove) error
}

// KeyMove moves the bot token held under From to To, with the value it holds. Its reverse undoes it.
type KeyMove struct {
	From  string
	To    string
	Value string
}

// LiveBots renames the bots running on the gateways of the daemon. It returns the kinds of the gateways whose bot could not follow, which keep the old name until the daemon restarts.
type LiveBots interface {
	RenameLive(ctx context.Context, name, newName string) []string
}

// Names renames an agent in the daemon state, so that its sessions, schedules and settings follow it. It saves once and keeps the state as it was when it fails.
type Names interface {
	RenameAgent(name, newName string) error
}

// Renamed says what a rename left behind: Unsynced names the gateways whose live bot still answers to the old name, and Triggers names the repositories whose issue trigger still names the old agent.
type Renamed struct {
	Unsynced []string
	Triggers []string
}

type keyPair struct {
	from         string
	to           string
	sharedFrom   bool
	sharedTarget bool
}

type tokenState struct {
	vaultValues map[string]string
	envValues   map[string]string
}

// Rename gives an agent a new name. Its bot tokens, on every gateway kind, move with it into the vault and the directory, and its live bots take the new name. A name already taken, or a token key that cannot move, refuses the rename before anything is written.
func (r *Roster) Rename(ctx context.Context, name, newName string) (Renamed, error) {
	if err := r.needs.Store.CheckRename(name, newName); err != nil {
		return Renamed{}, err
	}
	moves, err := r.tokenMoves(ctx, name, newName)
	if err != nil {
		return Renamed{}, err
	}
	err = r.writeTokens(ctx, moves)
	if err != nil {
		return Renamed{}, err
	}
	err = r.needs.Store.Rename(name, newName)
	if err != nil {
		return Renamed{}, r.restoreTokens(ctx, moves, err)
	}
	err = r.renameNames(name, newName)
	if err != nil {
		return Renamed{}, r.restoreHome(name, newName, r.restoreTokens(ctx, moves, err))
	}
	err = r.renameConnectors(ctx, name, newName)
	if err != nil {
		return Renamed{}, r.restoreHome(name, newName, r.restoreTokens(ctx, moves, r.restoreNames(name, newName, err)))
	}
	r.needs.Voices.MoveTokens(moves)
	return Renamed{Unsynced: r.renameLive(ctx, name, newName), Triggers: r.staleTriggers(name)}, nil
}

func (r *Roster) renameConnectors(ctx context.Context, name, newName string) error {
	if r.needs.Connectors == nil {
		return nil
	}
	return r.needs.Connectors.RenameAgent(ctx, name, newName)
}

func (r *Roster) restoreNames(name, newName string, cause error) error {
	if r.needs.Names == nil {
		return cause
	}
	if err := r.needs.Names.RenameAgent(newName, name); err != nil {
		return errors.Join(cause, fmt.Errorf("restore agent %s state: %w", name, err))
	}
	return cause
}

func (r *Roster) staleTriggers(name string) []string {
	if r.needs.IssueAgents == nil {
		return nil
	}
	agents, err := r.needs.IssueAgents()
	if err != nil {
		if r.needs.Log != nil {
			r.needs.Log.Warn("issue triggers not read after a rename", "agent", name, "err", err)
		}
		return nil
	}
	var repos []string
	for repo, agent := range agents {
		if slug.Of(agent) == name {
			repos = append(repos, repo)
		}
	}
	slices.Sort(repos)
	return repos
}

func (r *Roster) renameNames(name, newName string) error {
	if r.needs.Names == nil {
		return nil
	}
	return r.needs.Names.RenameAgent(name, newName)
}

func (r *Roster) restoreHome(name, newName string, cause error) error {
	if err := r.needs.Store.Rename(newName, name); err != nil {
		return errors.Join(cause, fmt.Errorf("restore agent %s home: %w", name, err))
	}
	return cause
}

func (r *Roster) writeTokens(ctx context.Context, moves []KeyMove) error {
	if len(moves) == 0 {
		return nil
	}
	return r.needs.Tokens.Exchange(ctx, moves)
}

func (r *Roster) restoreTokens(ctx context.Context, moves []KeyMove, cause error) error {
	if len(moves) == 0 {
		return cause
	}
	if err := r.writeTokens(context.WithoutCancel(ctx), reversed(moves)); err != nil {
		return errors.Join(cause, fmt.Errorf("restore bot tokens in the vault: %w", err))
	}
	return cause
}

func reversed(moves []KeyMove) []KeyMove {
	undo := make([]KeyMove, 0, len(moves))
	for _, move := range moves {
		undo = append(undo, KeyMove{From: move.To, To: move.From, Value: move.Value})
	}
	return undo
}

func (r *Roster) renameLive(ctx context.Context, name, newName string) []string {
	if r.needs.LiveBots == nil {
		return nil
	}
	return r.needs.LiveBots.RenameLive(ctx, name, newName)
}

func (r *Roster) tokenMoves(ctx context.Context, name, newName string) ([]KeyMove, error) {
	pairs, err := r.keyPairs(ctx, name, newName)
	if err != nil {
		return nil, err
	}
	if len(pairs) == 0 {
		return []KeyMove{}, nil
	}
	state, err := r.tokenState(ctx, pairs)
	if err != nil {
		return nil, err
	}
	return planMoves(pairs, state)
}

func planMoves(pairs []keyPair, state tokenState) ([]KeyMove, error) {
	moves := make([]KeyMove, 0, len(pairs))
	for _, pair := range pairs {
		move, moved, err := planMove(pair, state)
		if err != nil {
			return nil, err
		}
		if moved {
			moves = append(moves, move)
		}
	}
	return moves, nil
}

func planMove(pair keyPair, state tokenState) (KeyMove, bool, error) {
	secret, inVault := state.vaultValues[pair.from]
	envSecret, inEnv := state.envValues[pair.from]
	if !inVault && !inEnv {
		return KeyMove{}, false, nil
	}
	if inEnv && (!inVault || envSecret != secret) {
		return KeyMove{}, false, &BotKeyError{Key: pair.from, Cause: ErrBotKeyUnsynced}
	}
	if pair.sharedFrom {
		return KeyMove{}, false, &BotKeyError{Key: pair.from, Cause: ErrBotKeyShared}
	}
	if pair.sharedTarget {
		return KeyMove{}, false, &BotKeyError{Key: pair.to, Cause: ErrBotKeyShared}
	}
	_, targetInVault := state.vaultValues[pair.to]
	_, targetInEnv := state.envValues[pair.to]
	if targetInVault || targetInEnv {
		return KeyMove{}, false, &BotKeyError{Key: pair.to, Cause: ErrBotKeyTaken}
	}
	return KeyMove{From: pair.from, To: pair.to, Value: secret}, true, nil
}

func (r *Roster) keyPairs(ctx context.Context, name, newName string) ([]keyPair, error) {
	vaultKeys, err := r.vaultKeys(ctx)
	if err != nil {
		return nil, err
	}
	others, err := r.otherNames(name)
	if err != nil {
		return nil, err
	}
	kinds := r.heldKinds(name, vaultKeys)
	pairs := make([]keyPair, 0, len(kinds))
	for _, kind := range kinds {
		oldKey, newKey := BotTokenKey(kind, name), BotTokenKey(kind, newName)
		if oldKey != newKey {
			pairs = append(pairs, keyPair{
				from:         oldKey,
				to:           newKey,
				sharedFrom:   len(BotTokenSharers(kind, name, others)) > 0,
				sharedTarget: len(BotTokenSharers(kind, newName, others)) > 0,
			})
		}
	}
	return pairs, nil
}

func (r *Roster) otherNames(name string) ([]string, error) {
	agents, err := r.needs.Store.List()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(agents))
	for index := range agents {
		if agents[index].Name != name {
			names = append(names, agents[index].Name)
		}
	}
	return names, nil
}

func (r *Roster) heldKinds(name string, vaultKeys []string) []string {
	kinds := r.needs.Voices.HeldGateways(name)
	if r.needs.Gateways != nil {
		kinds = append(kinds, r.needs.Gateways()...)
	}
	suffix := botInfix + envSegment(name)
	for _, key := range vaultKeys {
		if kind, found := strings.CutSuffix(key, suffix); found && kind != "" {
			kinds = append(kinds, kind)
		}
	}
	normalized := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		normalized = append(normalized, envSegment(kind))
	}
	slices.Sort(normalized)
	return slices.Compact(normalized)
}

func (r *Roster) vaultKeys(ctx context.Context) ([]string, error) {
	if r.needs.Tokens == nil {
		return []string{}, nil
	}
	return r.needs.Tokens.Keys(ctx)
}

func (r *Roster) tokenState(ctx context.Context, pairs []keyPair) (tokenState, error) {
	keys := make([]string, 0, len(pairs)+len(pairs))
	envValues := make(map[string]string, cap(keys))
	for _, pair := range pairs {
		keys = append(keys, pair.from, pair.to)
		if value, found := r.needs.Voices.envValue(pair.from); found {
			envValues[pair.from] = value
		}
		if value, found := r.needs.Voices.envValue(pair.to); found {
			envValues[pair.to] = value
		}
	}
	vaultValues := make(map[string]string)
	if r.needs.Tokens != nil {
		read, err := r.needs.Tokens.Values(ctx, keys)
		if err != nil {
			return tokenState{}, err
		}
		vaultValues = read
	}
	return tokenState{vaultValues: vaultValues, envValues: envValues}, nil
}
