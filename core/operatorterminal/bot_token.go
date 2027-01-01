package operatorterminal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"golang.org/x/term"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/agentcmd"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/vault"
	"github.com/Herrscherd/herrscher/core/vault/vaultcmd"
)

var errBotTokenShared = errors.New("the bot token key is shared by several agents")

// BotTokenKeeper keeps bot tokens in the vault once the agent, gateway and key are checked.
type BotTokenKeeper struct {
	Messages  *clitext.Messages
	Language  i18n.Language
	Gateways  []string
	Agents    BotTokenAgents
	Variables *settings.Variables
	Read      func(prompt string) (string, bool, error)
	Lookup    func(key string) (string, bool)
}

// BotTokenAgents reads the agents a bot token can belong to.
type BotTokenAgents interface {
	Get(name string) (agent.Agent, bool)
	List() ([]agent.Agent, error)
}

// BotToken keeps the bot token typed at the operator's terminal for the agent and gateway named in args.
func BotToken(ctx context.Context, messages *clitext.Messages, lang i18n.Language, args []string) (string, error) {
	request, err := agentcmd.ParseTerminalToken(messages, args)
	if err != nil {
		return "", messages.Failure(lang, err, clitext.HostErrBotTokenOperands, nil)
	}
	keeper := BotTokenKeeper{
		Messages:  messages,
		Language:  lang,
		Gateways:  gatewayKinds(),
		Agents:    agent.NewStore(statedir.DefaultAgents()),
		Variables: settings.NewVariables(settings.Places{File: func() string { return "" }, Vault: vault.DefaultDir}),
		Read:      ReadHidden,
		Lookup:    os.LookupEnv,
	}
	return keeper.Keep(ctx, request)
}

// Keep checks the agent, gateway and key, then types and stores the token, and returns the reply.
func (k BotTokenKeeper) Keep(ctx context.Context, request agentcmd.TerminalToken) (string, error) {
	if _, found := k.Agents.Get(request.Name); !found {
		return "", &agent.NotFoundError{Name: request.Name}
	}
	if !slices.Contains(k.Gateways, request.Gateway) {
		return "", k.fail(&agent.UnknownBotGatewayError{Gateway: request.Gateway, Gateways: k.Gateways}, clitext.HostErrBotGateway, clitext.Params{
			clitext.ParamGateway: request.Gateway,
			clitext.ParamChoices: clitext.Choices(k.Gateways),
		})
	}
	key := agent.BotTokenKey(request.Gateway, request.Name)
	sharers, err := k.sharers(request, key)
	if err != nil {
		return "", err
	}
	if len(sharers) > 1 {
		return "", k.fail(errBotTokenShared, clitext.HostErrBotTokenShared, clitext.Params{
			clitext.ParamKey:     key,
			clitext.ParamChoices: clitext.Choices(sharers),
		})
	}
	token, err := k.typeToken(request)
	if err != nil {
		return "", err
	}
	kept, err := k.Variables.Set(ctx, key, token)
	if err != nil {
		return "", err
	}
	reply, err := vaultcmd.Keeper{Messages: k.Messages, Language: k.Language}.Reply(clitext.HostBotTokenKept, clitext.Params{
		clitext.ParamName:    request.Name,
		clitext.ParamGateway: request.Gateway,
		clitext.ParamKey:     key,
	}, kept.Home)
	if err != nil {
		return "", err
	}
	if _, shadowed := k.Lookup(key); !shadowed {
		return reply, nil
	}
	warning, err := k.Messages.Text(k.Language, clitext.HostBotTokenShadowed, clitext.Params{clitext.ParamKey: key})
	if err != nil {
		return "", err
	}
	return reply + "\n" + warning, nil
}

func (k BotTokenKeeper) sharers(request agentcmd.TerminalToken, key string) ([]string, error) {
	agents, err := k.Agents.List()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(agents))
	for _, listed := range agents {
		names = append(names, listed.Name)
	}
	return agent.BotTokenSharers(request.Gateway, request.Name, names), nil
}

func (k BotTokenKeeper) typeToken(request agentcmd.TerminalToken) (string, error) {
	prompt, err := k.Messages.Text(k.Language, clitext.HostBotTokenPrompt, clitext.Params{
		clitext.ParamName:    request.Name,
		clitext.ParamGateway: request.Gateway,
	})
	if err != nil {
		return "", err
	}
	raw, typed, err := k.Read(prompt)
	if err != nil {
		return "", err
	}
	if !typed {
		return "", k.fail(errBotTokenTerminalOnly, clitext.HostErrBotTokenNoTerminal, nil)
	}
	token := strings.TrimSpace(raw)
	if token == "" || !SafeValue(token) {
		return "", k.fail(errBotTokenInvalid, clitext.HostErrBotTokenInvalid, nil)
	}
	return token, nil
}

var (
	errBotTokenTerminalOnly = errors.New("the bot token is typed in a terminal")
	errBotTokenInvalid      = errors.New("the bot token is empty or unsafe")
)

func (k BotTokenKeeper) fail(cause error, key clitext.Key, params clitext.Params) error {
	return k.Messages.Failure(k.Language, cause, key, params)
}

func gatewayKinds() []string {
	plugins := plugin.Default.Gateways()
	kinds := make([]string, 0, len(plugins))
	for _, gateway := range plugins {
		kinds = append(kinds, gateway.Manifest.Kind)
	}
	slices.Sort(kinds)
	return kinds
}

// SafeValue reports whether value holds no blank and no control character.
func SafeValue(value string) bool {
	return !strings.ContainsFunc(value, func(char rune) bool {
		return unicode.IsSpace(char) || unicode.IsControl(char)
	})
}

// ReadHidden asks prompt and reads a trimmed line typed without echo, reporting false off a terminal.
func ReadHidden(prompt string) (string, bool, error) {
	stdin := int(os.Stdin.Fd())
	if !term.IsTerminal(stdin) {
		return "", false, nil
	}
	if _, err := fmt.Fprint(os.Stderr, prompt); err != nil {
		return "", false, err
	}
	typed, readErr := term.ReadPassword(stdin)
	if _, err := fmt.Fprintln(os.Stderr); err != nil {
		return "", false, errors.Join(readErr, err)
	}
	if readErr != nil {
		return "", false, readErr
	}
	return strings.TrimSpace(string(typed)), true, nil
}

// IsBotToken reports whether a command line is bot token, which runs at the terminal only.
func IsBotToken(cmd string, args []string) bool {
	return cmd == agentcmd.BotFamily && len(args) > 0 && args[0] == agentcmd.VerbBotToken
}
