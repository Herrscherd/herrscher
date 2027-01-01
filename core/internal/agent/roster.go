package agent

import (
	"cmp"
	"context"
	"log/slog"
	"maps"
	"slices"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

// RosterNeeds is everything a Roster is built from. Gateways names the running gateways, KnowsHost says whether sessions can run on a host, FallbackVendor names the vendor that serves a fallback model and refuses a model no vendor has, SessionsOf names the sessions that run an agent, SoulSessionsOf names those that kept a soul other than the one of the given fingerprint, and PullRequestAgentsOf names the agents that run a session holding a pull request. Voices may be nil.
type RosterNeeds struct {
	Store               *Store
	Voices              *Directory
	Gateways            func() []string
	KnowsHost           func(host string) bool
	FallbackVendor      func(modelID string) (string, error)
	SessionsOf          func(agent string) []string
	SoulSessionsOf      func(ctx context.Context, agent, fingerprint string) []SoulSession
	PullRequestAgentsOf func() []string
	MCPServers          func(ctx context.Context, name string) MCPSource
	Belongs             InOrganisation
	OrgKnown            func(org string) bool
	Log                 *slog.Logger
}

// Roster is the set of agents an operator manages. It names every agent by its slug.
type Roster struct {
	needs RosterNeeds
}

// NewRoster returns the roster built from needs.
func NewRoster(needs RosterNeeds) *Roster {
	return &Roster{needs: needs}
}

// Listed is one agent of a listing. SoulErr is why its persona cannot be read, in which case Soul is empty.
type Listed struct {
	Agent           Agent
	Soul            string
	SoulErr         error
	Default         bool
	DefaultReviewer bool
}

// Profile is everything the roster knows of one agent. Tokens says, for each gateway, whether the agent has its own bot there. SessionCount counts every session the agent runs, archived ones included. Reviews names the other agents with a pull request in one of their sessions, and is set only on the default reviewer.
type Profile struct {
	Agent        Agent
	Soul         string
	Reply        gateway.ReplyRule
	Channels     []Channel
	Tokens       map[string]bool
	Memory       MemoryBudget
	Skills       SkillsBudget
	Default      bool
	SessionCount int
	Reviews      []string
}

// Create adds the agent spec declares.
func (r *Roster) Create(spec CreateSpec) (Agent, error) {
	return r.needs.Store.Create(spec)
}

// List returns every agent. An agent whose persona cannot be read stays in the list, with the reason.
func (r *Roster) List() ([]Listed, error) {
	agents, err := r.needs.Store.List()
	if err != nil {
		return nil, err
	}
	defaultName := r.defaultName()
	reviewerName := r.reviewerName()
	listed := make([]Listed, 0, len(agents))
	for index := range agents {
		name := agents[index].Name
		soul, soulErr := r.needs.Store.Soul(name)
		listed = append(listed, Listed{
			Agent:           agents[index],
			Soul:            soul,
			SoulErr:         soulErr,
			Default:         name == defaultName,
			DefaultReviewer: name == reviewerName,
		})
	}
	return listed, nil
}

// Require refuses person the use of the agent called name when the agent's visibility excludes them. An agent that does not exist is left to the caller to refuse, and an empty name needs no agent.
func (r *Roster) Require(person, name string) error {
	if name == "" {
		return nil
	}
	current, found := r.needs.Store.Get(name)
	if !found {
		return nil
	}
	if current.VisibilityErr != nil && r.needs.Log != nil {
		r.needs.Log.Warn("agent visibility unreadable, the agent is closed to everyone but the local person", "agent", name, "err", current.VisibilityErr)
	}
	return MayUse(person, current, r.needs.Belongs)
}

// Profile returns the profile of the agent called name.
func (r *Roster) Profile(name string) (Profile, error) {
	current, found := r.needs.Store.Get(name)
	if !found {
		return Profile{}, &NotFoundError{Name: name}
	}
	soul, err := r.needs.Store.Soul(name)
	if err != nil {
		return Profile{}, &UnreadableError{Part: PartSoul, Name: name, Err: err}
	}
	profile := Profile{Agent: current, Soul: soul, Tokens: r.tokens(name), Default: r.defaultName() == name, SessionCount: len(r.needs.SessionsOf(name))}
	if err := r.readVoice(name, &profile); err != nil {
		return Profile{}, &UnreadableError{Part: PartVoice, Name: name, Err: err}
	}
	if r.reviewerName() == name {
		profile.Reviews = r.reviewsOf(name)
	}
	return profile, nil
}

func (r *Roster) reviewsOf(name string) []string {
	others := slices.DeleteFunc(slices.Clone(r.needs.PullRequestAgentsOf()), func(other string) bool { return other == name })
	return slices.Sorted(slices.Values(others))
}

// SoulHistory returns the versions of the persona of an agent, the current one first.
func (r *Roster) SoulHistory(name string) ([]SoulVersion, error) {
	return r.needs.Store.SoulHistory(name)
}

// SharedSoul returns the shared text every agent receives, found false when none is set.
func (r *Roster) SharedSoul() (SharedSoul, bool, error) {
	return r.needs.Store.SharedSoul()
}

// SetSharedSoul writes or, with an empty text, removes the shared text every agent receives.
func (r *Roster) SetSharedSoul(name, text string) error {
	return r.needs.Store.SetSharedSoul(name, text)
}

func (r *Roster) readVoice(name string, profile *Profile) error {
	var err error
	if profile.Reply, err = r.needs.Store.Reply(name); err != nil {
		return err
	}
	if profile.Channels, err = r.needs.Store.Channels(name); err != nil {
		return err
	}
	if profile.Memory, err = r.needs.Store.MemoryBudget(name); err != nil {
		return err
	}
	profile.Skills, err = r.needs.Store.SkillsBudget(name)
	return err
}

// SetSoul replaces the persona of an agent.
func (r *Roster) SetSoul(name, soul string) error {
	return r.needs.Store.SetSoul(name, soul)
}

// SetReply changes when an agent answers, and where when channels names at least one conversation. The change holds at once for the agent's next message.
func (r *Roster) SetReply(name string, rule gateway.ReplyRule, channels []Channel) error {
	defer r.needs.Voices.InvalidateVoices()
	if len(channels) == 0 {
		return r.needs.Store.SetReply(name, rule)
	}
	return r.needs.Store.SetReplyWithChannels(name, rule, channels)
}

// AddChannel makes an agent answer in one more conversation, after the ones it already answers in, and drops the voices read before.
func (r *Roster) AddChannel(name string, channel Channel) (ChannelPlacement, error) {
	defer r.needs.Voices.InvalidateVoices()
	return r.needs.Store.AddChannel(name, channel)
}

// Rename gives an agent a new name. An agent that has its own bot on a gateway keeps its name, since the bot token is filed under it.
func (r *Roster) Rename(name, newName string) error {
	if err := r.refuseWithBot(name); err != nil {
		return err
	}
	return r.needs.Store.Rename(name, newName)
}

// Delete removes an agent and returns, in order, the sessions that keep its name. An agent that has its own bot on a gateway is not removed.
func (r *Roster) Delete(name string) ([]string, error) {
	if err := r.refuseWithBot(name); err != nil {
		return nil, err
	}
	linked := slices.Sorted(slices.Values(r.needs.SessionsOf(name)))
	if err := r.needs.Store.Delete(name); err != nil {
		return nil, err
	}
	return linked, nil
}

// SoulSessions lists the sessions of the agent called name whose soul differs from the one it holds now, sorted by name.
func (r *Roster) SoulSessions(ctx context.Context, name string) ([]SoulSession, error) {
	soul, err := r.needs.Store.Soul(name)
	if err != nil {
		return nil, &UnreadableError{Part: PartSoul, Name: name, Err: err}
	}
	stale := slices.Clone(r.needs.SoulSessionsOf(ctx, name, SoulFingerprint(soul)))
	slices.SortFunc(stale, func(left, right SoulSession) int { return cmp.Compare(left.Name, right.Name) })
	return stale, nil
}

// SetDefault makes an agent the one a session runs when it names none. An empty name leaves no default.
func (r *Roster) SetDefault(name string) error {
	return r.needs.Store.SetDefault(name)
}

// SetDefaultReviewer makes an agent the one that reviews pull requests, replacing the previous reviewer. An empty name leaves no default reviewer.
func (r *Roster) SetDefaultReviewer(name string) error {
	return r.needs.Store.SetDefaultReviewer(name)
}

func (r *Roster) defaultName() string {
	return DefaultInUse(r.needs.Store, r.needs.Log)
}

func (r *Roster) reviewerName() string {
	return namedInUse(r.needs.Store.DefaultReviewer, r.needs.Store.Get, r.needs.Log, "default reviewer")
}

func (r *Roster) tokens(name string) map[string]bool {
	tokens := make(map[string]bool)
	for _, gatewayKind := range r.needs.Gateways() {
		tokens[gatewayKind] = r.needs.Voices.HasToken(gatewayKind, name)
	}
	for _, gatewayKind := range r.needs.Voices.HeldGateways(name) {
		tokens[gatewayKind] = true
	}
	return tokens
}

func (r *Roster) refuseWithBot(name string) error {
	if slices.Contains(slices.Collect(maps.Values(r.tokens(name))), true) {
		return &HasBotError{Name: name}
	}
	return nil
}

// DefaultSource is what DefaultInUse reads.
type DefaultSource interface {
	Default() (string, error)
	Get(name string) (Agent, bool)
}

// DefaultInUse returns the name of the default agent, or nothing when source has none. A default that cannot be read, or that names an agent that no longer exists, counts as none and is logged.
func DefaultInUse(source DefaultSource, log *slog.Logger) string {
	return namedInUse(source.Default, source.Get, log, "default agent")
}

func namedInUse(read func() (string, error), get func(string) (Agent, bool), log *slog.Logger, role string) string {
	name, err := read()
	if err != nil {
		log.Warn("default ignored, its file cannot be read", "role", role, "err", err)
		return ""
	}
	if name == "" {
		return ""
	}
	if _, found := get(name); !found {
		log.Warn("default ignored, the agent it names does not exist", "role", role, "agent", name)
		return ""
	}
	return name
}

// StoreAvatar keeps a picture of an agent under the pictures shared by every agent and returns its value.
func (r *Roster) StoreAvatar(name string, content []byte) (string, error) {
	return r.needs.Store.StoreAvatar(name, content)
}

// ReadAvatar returns the bytes of a picture kept by StoreAvatar.
func (r *Roster) ReadAvatar(value string) ([]byte, error) {
	return r.needs.Store.ReadAvatar(value)
}

// Agent returns the agent called name, and whether it exists.
func (r *Roster) Agent(name string) (Agent, bool) {
	return r.needs.Store.Get(name)
}

// AvatarVersions returns the pictures an agent has stored, the most recent first.
func (r *Roster) AvatarVersions(name string) ([]AvatarVersion, error) {
	return r.needs.Store.AvatarVersions(name)
}

// SetAvatarFrame keeps the framing of the picture of an agent.
func (r *Roster) SetAvatarFrame(name string, frame AvatarFrame) error {
	return r.needs.Store.SetAvatarFrame(name, frame)
}

// Duo returns the duo setting: its moment, and the default reviewer it runs with. A moment that cannot be read is logged and counts as DuoRequest.
func (r *Roster) Duo() Duo {
	return ReadDuo(r.needs.Store, r.needs.Log)
}

// SetDuo sets when the default reviewer reads the work of a session.
func (r *Roster) SetDuo(moment DuoMoment) error {
	return r.needs.Store.SetDuo(moment)
}
