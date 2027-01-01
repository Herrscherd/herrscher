package agent

import (
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
)

const voiceCacheTTL = 5 * time.Second

// Directory lists the agents of a Store with how each speaks on a gateway. The
// bot tokens are a snapshot of the environment taken when the Directory is built;
// reply rules and channels are reread from disk when the cache is older than its
// time to live.
type Directory struct {
	store  *Store
	tokens map[string]string
	log    *slog.Logger
	now    func() time.Time
	ttl    time.Duration

	mu       sync.Mutex
	loaded   bool
	loadedAt time.Time
	rules    []voiceRule
	bots     map[string]botSnapshot
	warned   map[string]bool
}

type voiceRule struct {
	agent    string
	reply    gateway.ReplyRule
	channels []Channel
}

type botSnapshot struct {
	loadedAt time.Time
	rules    map[string]bots.Rule
}

// NewDirectory builds the directory of store. environ is the environment of the
// daemon, as os.Environ returns it: only the entries naming a bot token are kept.
// A nil log uses the default logger.
func NewDirectory(store *Store, environ []string, log *slog.Logger) *Directory {
	if log == nil {
		log = slog.Default()
	}
	return &Directory{
		store:  store,
		tokens: tokensOf(environ),
		log:    log,
		now:    time.Now,
		ttl:    voiceCacheTTL,
		bots:   make(map[string]botSnapshot),
		warned: make(map[string]bool),
	}
}

func tokensOf(environ []string) map[string]string {
	tokens := make(map[string]string)
	for _, entry := range environ {
		key, value, found := strings.Cut(entry, "=")
		if found && value != "" && strings.Contains(key, botInfix) {
			tokens[key] = value
		}
	}
	return tokens
}

// AgentVoices lists every agent with how it speaks on the gateway of that kind,
// sorted by agent name. An agent whose rules cannot be read is listed as never
// answering. A bot token shared by two agents is given to neither of them.
func (d *Directory) AgentVoices(gatewayKind string) []gateway.AgentVoice {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	rules := d.currentLocked()
	botRules := d.botRulesLocked(gatewayKind, rules)
	voices := make([]gateway.AgentVoice, 0, len(rules))
	for _, rule := range rules {
		bot := botRules[rule.agent]
		voices = append(voices, gateway.AgentVoice{
			Agent:    rule.agent,
			Token:    d.tokenLocked(gatewayKind, rule.agent, rules),
			Reply:    rule.reply,
			Channels: channelsOn(gatewayKind, rule.channels),
			Paused:   !bot.Active,
			Ignores:  bot.Ignores(),
			Presence: bot.Presence(),
		})
	}
	slices.SortFunc(voices, func(a, b gateway.AgentVoice) int { return strings.Compare(a.Agent, b.Agent) })
	return voices
}

// InvalidateVoices makes the next read reload the rules from disk.
func (d *Directory) InvalidateVoices() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.loaded = false
	d.bots = make(map[string]botSnapshot)
}

// HasToken reports whether an agent has its own bot token on the gateway of
// that kind. The token itself is never returned.
func (d *Directory) HasToken(gatewayKind, agent string) bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.tokenLocked(gatewayKind, agent, d.currentLocked()).Valid()
}

// TokenOf returns the bot token an agent holds on a gateway kind, or an invalid token when it holds none or shares its key with another agent.
func (d *Directory) TokenOf(gatewayKind, agent string) gateway.BotToken {
	if d == nil {
		return gateway.BotToken{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.tokenLocked(gatewayKind, agent, d.currentLocked())
}

// HeldGateways lists the sorted gateway kinds holding a stored bot token for an agent.
func (d *Directory) HeldGateways(agent string) []string {
	if d == nil {
		return nil
	}
	suffix := botInfix + envSegment(agent)
	var kinds []string
	for key := range d.tokens {
		if kind, found := strings.CutSuffix(key, suffix); found && kind != "" {
			kinds = append(kinds, strings.ToLower(kind))
		}
	}
	slices.Sort(kinds)
	return kinds
}

func (d *Directory) tokenLocked(gatewayKind, agent string, rules []voiceRule) gateway.BotToken {
	key := BotTokenKey(gatewayKind, agent)
	secret, ok := d.tokens[key]
	if !ok {
		return gateway.BotToken{}
	}
	if d.sharedLocked(gatewayKind, key, rules) {
		return gateway.BotToken{}
	}
	token, err := gateway.NewBotToken(secret)
	if err != nil {
		if d.firstTime("token:" + key) {
			d.log.Warn("bot token refused, the agent speaks as the gateway's own bot", "key", key, "reason", "invalid bot token")
		}
		return gateway.BotToken{}
	}
	return token
}

func (d *Directory) sharedLocked(gatewayKind, key string, rules []voiceRule) bool {
	holders := 0
	for _, rule := range rules {
		if BotTokenKey(gatewayKind, rule.agent) == key {
			holders++
		}
	}
	if holders <= 1 {
		return false
	}
	if d.firstTime("clash:" + key) {
		d.log.Warn("agents share one bot token key, none of them gets its token", "key", key)
	}
	return true
}

func (d *Directory) currentLocked() []voiceRule {
	now := d.now()
	if d.loaded && now.Sub(d.loadedAt) < d.ttl {
		return d.rules
	}
	d.rules = d.readLocked()
	d.loaded = true
	d.loadedAt = now
	return d.rules
}

func (d *Directory) botRulesLocked(gatewayKind string, rules []voiceRule) map[string]bots.Rule {
	now := d.now()
	if snapshot, held := d.bots[gatewayKind]; held && now.Sub(snapshot.loadedAt) < d.ttl {
		return snapshot.rules
	}
	read := make(map[string]bots.Rule, len(rules))
	for _, rule := range rules {
		bot, err := d.store.BotRule(rule.agent, gatewayKind)
		if err != nil {
			if d.firstTime("bot:" + rule.agent + "\x00" + gatewayKind + err.Error()) {
				d.log.Warn("agent bot rule unreadable, the agent is treated as paused", "agent", rule.agent, "gateway", gatewayKind, "err", err)
			}
			bot = bots.Rule{}
		}
		read[rule.agent] = bot
	}
	d.bots[gatewayKind] = botSnapshot{loadedAt: now, rules: read}
	return read
}

func (d *Directory) readLocked() []voiceRule {
	names, err := d.store.names()
	if err != nil {
		if d.firstTime("list:" + err.Error()) {
			d.log.Warn("agent list unreadable, agents keep their last rules", "err", err)
		}
		return d.rules
	}
	rules := make([]voiceRule, 0, len(names))
	for _, name := range names {
		rules = append(rules, d.ruleOf(name))
	}
	return rules
}

func (d *Directory) ruleOf(name string) voiceRule {
	reply, err := d.store.Reply(name)
	if err != nil {
		if d.firstTime("reply:" + name + err.Error()) {
			d.log.Warn("agent reply rule unreadable, the agent is treated as never", "agent", name, "err", err)
		}
		return voiceRule{agent: name, reply: gateway.ReplyNever}
	}
	channels, err := d.store.Channels(name)
	if err != nil {
		if d.firstTime("channels:" + name + err.Error()) {
			d.log.Warn("agent channels unreadable, the agent is treated as never", "agent", name, "err", err)
		}
		return voiceRule{agent: name, reply: gateway.ReplyNever}
	}
	return voiceRule{agent: name, reply: reply, channels: channels}
}

func (d *Directory) firstTime(key string) bool {
	if d.warned[key] {
		return false
	}
	d.warned[key] = true
	return true
}

func channelsOn(gatewayKind string, channels []Channel) []string {
	out := make([]string, 0, len(channels))
	for _, channel := range channels {
		if channel.Gateway == gatewayKind {
			out = append(out, channel.Conversation)
		}
	}
	return out
}
