// Package cli is the native, channel-agnostic command dispatcher. It holds
// declared contracts.Cmd values keyed by their namespace Path and resolves an
// argv invocation to one. It imports only contracts: a command's Run may close
// over anything (a gateway client, a backend), but the registry never sees it.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errEmptyPath        = errors.New("cli: command with empty path")
	errDuplicateCommand = errors.New("cli: duplicate command")
	errUnknownCommand   = errors.New("unknown command")
	errMissingRequired  = errors.New("missing required")
	errUnknownFlag      = errors.New("unknown flag")
	errFlagNeedsValue   = errors.New("needs a value")
	errMountOverlap     = localized.NewSentinel(clitext.CliTreeFaultOverlap, "a mounted command overlaps a registered command")
	errMissingKey       = localized.NewSentinel(clitext.CliTreeFaultKeyMissing, "a mounted command has no declared help key")
	errUntextKey        = localized.NewSentinel(clitext.CliTreeFaultKeyText, "a help key of a mounted command has no text in every language")
)

// Registry holds the commands a process can run, keyed by their verb path.
type Registry struct {
	cmds        []contracts.Cmd
	tree        contracts.Tree
	runners     map[string]Runner
	helpParams  map[clitext.Key]clitext.Params
	messages    *clitext.Messages
	secrets     map[string]map[string]bool
	credentials map[string]map[string]bool
	commands    map[string]map[string]bool
	catalogs    map[string]bool
}

// Contributed reports whether the command at path is a leaf mounted from a plugin.
func (r *Registry) Contributed(path []string) bool {
	facts, mounted := r.Index().Mounted(path)
	return mounted && facts.Contributed
}

func overlapping(a, b []string) bool {
	return slices.Equal(a, b) || strictPrefix(a, b) || strictPrefix(b, a)
}

func strictPrefix(prefix, path []string) bool {
	return len(prefix) < len(path) && slices.Equal(prefix, path[:len(prefix)])
}

// RedactedValue stands in for a value that a rendering must not show.
const RedactedValue = "…"

// MarkSecret declares the params of the command at path whose values a rendering must never show.
func (r *Registry) MarkSecret(path []string, names ...string) {
	r.secrets = markParams(r.secrets, path, names)
}

func markParams(table map[string]map[string]bool, path, names []string) map[string]map[string]bool {
	if table == nil {
		table = make(map[string]map[string]bool)
	}
	marked := table[key(path)]
	if marked == nil {
		marked = make(map[string]bool)
		table[key(path)] = marked
	}
	for _, name := range names {
		marked[name] = true
	}
	return table
}

// Secretive reports whether the command at path declares a secret or a URL param whose credentials are hidden.
func (r *Registry) Secretive(path []string) bool {
	return len(r.secrets[key(path)]) > 0 || len(r.credentials[key(path)]) > 0
}

// Redacted returns the argv a parsed invocation of path stands for, with every secret value replaced by RedactedValue,
// wherever the value was written: as a named flag in either form, or as a positional token. A URL param declared as a
// credential URL keeps its URL but loses the user and password in it.
func (r *Registry) Redacted(path []string, input contracts.Input) []string {
	return r.argv(path, input, true)
}

// Masks reports whether Redacted shows the command at path differently from its plain argv, that is whether a value
// of it is hidden at all.
func (r *Registry) Masks(path []string, input contracts.Input) bool {
	return !slices.Equal(r.argv(path, input, false), r.argv(path, input, true))
}

func (r *Registry) argv(path []string, input contracts.Input, redact bool) []string {
	marked := r.secrets[key(path)]
	credentials := r.credentials[key(path)]
	commands := r.commands[key(path)]
	tokens := append([]string{}, path...)
	names := make([]string, 0, len(input.Args))
	for name := range input.Args {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		value := input.Args[name]
		switch {
		case !redact:
		case marked[name]:
			value = RedactedValue
		case credentials[name]:
			value = redactCredentials(value)
		case commands[name]:
			value = RedactCommand(value)
		}
		tokens = append(tokens, "--"+name, value)
	}
	for _, token := range input.Rest {
		tokens = append(tokens, r.redactPositional(path, len(credentials) > 0, token, redact))
	}
	return tokens
}

func (r *Registry) redactPositional(path []string, hasCredentialURL bool, token string, redact bool) string {
	switch {
	case !redact:
		return token
	case hasCredentialURL && isURL(token):
		return redactCredentials(token)
	case r.Secretive(path):
		return RedactedValue
	default:
		return redactKnownTokens(redactCredentials(token))
	}
}

// NewRegistry returns an empty Registry whose usage errors and help texts render through messages.
func NewRegistry(messages *clitext.Messages) *Registry {
	return &Registry{messages: messages}
}

// ParseNode resolves args against the family or leaf node, as a registry would, and parses the arguments that follow the
// longest declared path. It mounts nothing in any registry and touches no state. It returns the resolved path, or the
// usage error a registry would report for an unknown command.
func ParseNode(messages *clitext.Messages, node contracts.TreeNode, args []string) ([]string, contracts.Input, error) {
	var tree contracts.Tree
	if err := tree.Insert(contracts.Native(), node); err != nil {
		return nil, contracts.Input{}, err
	}
	leaf, rest, ok := tree.Lookup(args)
	if !ok {
		return nil, contracts.Input{}, usageFailure(messages, errUnknownCommand, clitext.Params{clitext.ParamName: strconv.Quote(strings.Join(args, " "))})
	}
	facts := leaf.Facts()
	input, err := NewRegistry(messages).parse(contracts.Cmd{Path: facts.Path, Params: facts.Params}, rest)
	return facts.Path, input, err
}

// Mount inserts a family or a leaf of the command tree under root. The registry is left unchanged when the tree refuses
// the node, or when a mounted path overlaps a registered command.
func (r *Registry) Mount(root contracts.Root, node contracts.TreeNode) error {
	return r.MountAll(root, []contracts.TreeNode{node}, nil)
}

// MountAll mounts every node under root, all or none: the registry is left unchanged when the tree refuses one of them,
// when a mounted path overlaps a registered command, or when admit refuses a leaf path that the nodes add.
func (r *Registry) MountAll(root contracts.Root, nodes []contracts.TreeNode, admit func(path []string) error) error {
	candidate := r.tree
	for _, node := range nodes {
		if err := candidate.Insert(root, node); err != nil {
			return err
		}
	}
	known := make(map[string]bool)
	for _, spec := range r.tree.Specs() {
		known[key(spec.Path)] = true
	}
	for _, spec := range candidate.Specs() {
		if path, overlap := r.registeredOverlap(spec.Path); overlap {
			return fmt.Errorf("%w %q %q", errMountOverlap, key(spec.Path), key(path))
		}
		if known[key(spec.Path)] || admit == nil {
			continue
		}
		if err := admit(spec.Path); err != nil {
			return err
		}
	}
	r.tree = candidate
	r.markShown(candidate.Specs())
	return nil
}

func (r *Registry) markShown(specs []contracts.Spec) {
	for _, spec := range specs {
		for _, param := range spec.Params {
			switch param.Shown {
			case contracts.ShownSecret:
				r.secrets = markParams(r.secrets, spec.Path, []string{param.Name})
			case contracts.ShownCredentialURL:
				r.credentials = markParams(r.credentials, spec.Path, []string{param.Name})
			case contracts.ShownCommand:
				r.commands = markParams(r.commands, spec.Path, []string{param.Name})
			case contracts.ShownPlain:
			}
		}
	}
}

func (r *Registry) registeredOverlap(path []string) ([]string, bool) {
	for index := range r.cmds {
		if overlapping(r.cmds[index].Path, path) {
			return r.cmds[index].Path, true
		}
	}
	return nil, false
}

// SetHelpParams sets the parameters that a help key takes when the registry renders it,
// such as the roles that a grant can name.
func (r *Registry) SetHelpParams(key clitext.Key, params clitext.Params) {
	if r.helpParams == nil {
		r.helpParams = make(map[clitext.Key]clitext.Params)
	}
	r.helpParams[key] = params
}

func key(path []string) string { return strings.Join(path, " ") }

// Add registers a command. It rejects an empty path, a duplicate path, or a path that overlaps a mounted one.
func (r *Registry) Add(cmd contracts.Cmd) error {
	if len(cmd.Path) == 0 {
		return errEmptyPath
	}
	for index := range r.cmds {
		if key(r.cmds[index].Path) == key(cmd.Path) {
			return fmt.Errorf("%w %q", errDuplicateCommand, key(cmd.Path))
		}
	}
	for _, spec := range r.tree.Specs() {
		if overlapping(spec.Path, cmd.Path) {
			return fmt.Errorf("%w %q %q", errMountOverlap, key(cmd.Path), key(spec.Path))
		}
	}
	r.cmds = append(r.cmds, cmd)
	return nil
}

// Families returns the first word of every registered path.
func (r *Registry) Families() map[string]bool {
	commands := r.Commands()
	families := make(map[string]bool, len(commands))
	for index := range commands {
		if len(commands[index].Path) > 0 {
			families[commands[index].Path[0]] = true
		}
	}
	return families
}

// Dispatch runs the command named by args and returns its result unrendered.
func (r *Registry) Dispatch(ctx context.Context, args []string) (contracts.Result, error) {
	cmd, rest, ok := r.lookup(args)
	if !ok {
		return contracts.Result{}, usageFailure(r.messages, errUnknownCommand, clitext.Params{clitext.ParamName: strconv.Quote(strings.Join(args, " "))})
	}
	input, err := r.parse(cmd, rest)
	if err != nil {
		return contracts.Result{}, err
	}
	return cmd.Run(ctx, input)
}

func (r *Registry) lookup(args []string) (contracts.Cmd, []string, bool) {
	if leaf, rest, ok := r.tree.Lookup(args); ok {
		return r.mountedCmd(leaf.Facts()), rest, true
	}
	cmd, rest := r.match(args)
	if cmd == nil {
		return contracts.Cmd{}, nil, false
	}
	return *cmd, rest, true
}

// Commands returns every command the registry runs: the registered ones and the mounted leaves, each once.
func (r *Registry) Commands() []contracts.Cmd {
	commands := slices.Clone(r.cmds)
	for _, spec := range r.tree.Specs() {
		if leaf, _, ok := r.tree.Lookup(spec.Path); ok {
			commands = append(commands, r.mountedCmd(leaf.Facts()))
		}
	}
	return commands
}

func (r *Registry) mountedCmd(facts contracts.Facts) contracts.Cmd {
	cmd := contracts.Cmd{Path: facts.Path, Params: facts.Params, Help: facts.Help, Run: r.runnerAt(facts.Path), ReadOnly: facts.Effect == contracts.EffectRead, UIReach: facts.Reach, Bound: facts.Bound}
	if access := mountedAccess(facts); access != nil {
		cmd.Access = *access
	}
	return cmd
}

func mountedAccess(facts contracts.Facts) *contracts.Access {
	if facts.Resource == "" {
		return nil
	}
	return &contracts.Access{Resource: facts.Resource, Level: facts.Effect.Level()}
}

func (r *Registry) runnerAt(path []string) Runner {
	if run, wrapped := r.runners[key(path)]; wrapped {
		return run
	}
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		leaf, _, _ := r.tree.Lookup(path)
		return leaf.Exec(ctx, input)
	}
}

// TextRenderer is a data value that knows its text form. It receives the messages and the language it needs to translate its own labels.
type TextRenderer interface {
	RenderText(messages *clitext.Messages, lang i18n.Language) (string, error)
}

var errNotTextual = errors.New("cli.data-not-textual")

const flagJSON = "--json"

// WantsJSON reports whether an argv asks for the JSON form of its result, as the parser reads it: a --json token that
// a flag takes as its value does not count.
func (r *Registry) WantsJSON(args []string) bool {
	cmd, rest, ok := r.lookup(args)
	if !ok {
		return false
	}
	input, err := r.parse(cmd, rest)
	return err == nil && input.JSON
}

// Render is the single point that chooses the format of a command outcome.
func Render(messages *clitext.Messages, res contracts.Result, err error, asJSON bool, lang i18n.Language) (string, error) {
	if stopped, ok := errors.AsType[stoppedError](err); ok {
		return "", renderStopped(messages, stopped, asJSON, lang)
	}
	if err != nil {
		return "", Localize(messages, err, lang)
	}
	if text, ok := res.Rendered(); ok {
		return text, nil
	}
	lang = orEnglish(lang)
	if notice, ok := res.Notice(); ok {
		return contracts.NewRenderer().Render(lang, notice)
	}
	return renderData(messages, res.Data(), asJSON, lang)
}

func renderStopped(messages *clitext.Messages, stopped stoppedError, asJSON bool, lang i18n.Language) error {
	text, err := renderData(messages, stopped.result.Data(), asJSON, orEnglish(lang))
	if err != nil {
		return Localize(messages, errors.Join(stopped.cause, err), lang)
	}
	return partialError{err: Localize(messages, stopped.cause, lang), partial: text}
}

func renderData(messages *clitext.Messages, data any, asJSON bool, lang i18n.Language) (string, error) {
	switch value := data.(type) {
	case nil:
		return "", nil
	case string:
		return value, nil
	}
	if asJSON {
		encoded, err := json.Marshal(data)
		return string(encoded), err
	}
	renderer, ok := data.(TextRenderer)
	if !ok {
		return "", fmt.Errorf("%w: %T", errNotTextual, data)
	}
	return renderer.RenderText(messages, lang)
}

func (r *Registry) resolve(args []string) ([]string, contracts.Input, bool) {
	cmd, rest, ok := r.lookup(args)
	if !ok {
		return nil, contracts.Input{}, false
	}
	input, parseErr := r.parse(cmd, rest)
	_ = parseErr
	return cmd.Path, input, true
}

// Run invokes the command at an exact path with a pre-built Input, skipping argv
// parsing. It is the typed seam for programmatic callers (e.g. the hub's typed
// SessionControl methods) so they never assemble stringly-typed flag argv that
// could silently drift from the declared params. Required params are still
// checked, so a typed caller gets the same validation as the CLI.
func (r *Registry) Run(ctx context.Context, path []string, input contracts.Input) (contracts.Result, error) {
	cmd, found := r.commandAt(path)
	if !found {
		return contracts.Result{}, usageFailure(r.messages, errUnknownCommand, clitext.Params{clitext.ParamName: strconv.Quote(key(path))})
	}
	if input.Args == nil {
		input.Args = make(map[string]string)
	}
	if err := r.missingRequired(cmd.Path, cmd.Params, input.Args); err != nil {
		return contracts.Result{}, err
	}
	return cmd.Run(ctx, input)
}

func (r *Registry) commandAt(path []string) (contracts.Cmd, bool) {
	commands := r.Commands()
	for index := range commands {
		if key(commands[index].Path) == key(path) {
			return commands[index], true
		}
	}
	return contracts.Cmd{}, false
}

// ReadOnly reports whether the command at path declared itself read only.
func (r *Registry) ReadOnly(path []string) bool {
	cmd, _ := r.commandAt(path)
	return cmd.ReadOnly
}

// DeclaredBound returns the bound of the command named by args: zero for a listed command that declares none, DefaultBound for a mounted leaf that declares none.
func (r *Registry) DeclaredBound(args []string) time.Duration {
	cmd, _, ok := r.lookup(args)
	if !ok {
		return 0
	}
	return cmd.Bound
}

// Runner is a command's handler, named so a caller can wrap one.
type Runner func(context.Context, contracts.Input) (contracts.Result, error)

// Intercept wraps the handler of every registered command whose Path starts with
// prefix. wrap receives the command as declared and its current handler, and
// returns the handler to run in its place; returning next leaves the command
// untouched. Commands added afterwards are not wrapped, so a caller installs its
// interceptors once the registry is complete.
func (r *Registry) Intercept(prefix []string, wrap func(cmd contracts.Cmd, next Runner) Runner) {
	for i := range r.cmds {
		cmd := &r.cmds[i]
		if len(cmd.Path) < len(prefix) || !hasPrefix(cmd.Path, prefix) {
			continue
		}
		cmd.Run = wrap(*cmd, cmd.Run)
	}
	for _, spec := range r.tree.Specs() {
		if len(spec.Path) < len(prefix) || !hasPrefix(spec.Path, prefix) {
			continue
		}
		if r.runners == nil {
			r.runners = make(map[string]Runner)
		}
		cmd, _ := r.commandAt(spec.Path)
		r.runners[key(spec.Path)] = wrap(cmd, r.runnerAt(spec.Path))
	}
}

func (r *Registry) match(args []string) (*contracts.Cmd, []string) {
	var best *contracts.Cmd
	bestLen := 0
	for i := range r.cmds {
		cmd := &r.cmds[i]
		if len(cmd.Path) > len(args) || len(cmd.Path) <= bestLen {
			continue
		}
		if hasPrefix(args, cmd.Path) {
			best = cmd
			bestLen = len(cmd.Path)
		}
	}
	if best == nil {
		return nil, nil
	}
	return best, args[bestLen:]
}

func hasPrefix(args, path []string) bool {
	for i, p := range path {
		if args[i] != p {
			return false
		}
	}
	return true
}

// FlagArg spells a flag and its value as the tokens a dispatch should carry.
//
// parse takes the token after a flag as that flag's value only when it does not
// itself begin with "--", so a value that does needs the inline "--name=value"
// form. The two-token form is used for every other value.
func FlagArg(name, value string) []string {
	if strings.HasPrefix(value, "--") {
		return []string{"--" + name + "=" + value}
	}
	return []string{"--" + name, value}
}

// BareSwitches writes every bare --name of names as --name=true, so that the token that follows a switch stays a
// positional instead of becoming its value.
func BareSwitches(args []string, names ...string) []string {
	explicit := slices.Clone(args)
	for index, token := range explicit {
		if name, ok := strings.CutPrefix(token, "--"); ok && slices.Contains(names, name) {
			explicit[index] = token + "=true"
		}
	}
	return explicit
}

func isParam(c contracts.Cmd, name string) (contracts.Param, bool) {
	for _, param := range c.Params {
		if param.Name == name {
			return param, true
		}
	}
	return contracts.Param{}, false
}

func flagParam(cmd contracts.Cmd, typed string) (string, contracts.Param, bool) {
	if param, ok := isParam(cmd, typed); ok {
		return typed, param, true
	}
	hyphenated := strings.ReplaceAll(typed, "_", "-")
	param, ok := isParam(cmd, hyphenated)
	return hyphenated, param, ok
}

func (r *Registry) parse(cmd contracts.Cmd, rest []string) (contracts.Input, error) {
	input, err := r.parseTokens(cmd, rest)
	if err != nil {
		return input, err
	}
	return input, r.missingRequired(cmd.Path, cmd.Params, input.Args)
}

func (r *Registry) parseTokens(cmd contracts.Cmd, rest []string) (contracts.Input, error) {
	input := contracts.Input{Args: make(map[string]string)}
	var first error
	for index := 0; index < len(rest); index++ {
		tok := rest[index]
		switch {
		case tok == flagJSON:
			input.JSON = true
		case !strings.HasPrefix(tok, "--"):
			input.Rest = append(input.Rest, tok)
		default:
			consumed, err := r.parseFlag(cmd, rest, index, input)
			if err != nil {
				if first == nil {
					first = err
				}
				index += valueOfRejectedFlag(rest, index)
				continue
			}
			index += consumed
		}
	}
	return input, first
}

func (r *Registry) rejects(args []string) bool {
	cmd, rest, ok := r.lookup(args)
	if !ok {
		return false
	}
	_, err := r.parseTokens(cmd, rest)
	return err != nil
}

func valueOfRejectedFlag(rest []string, index int) int {
	if strings.Contains(rest[index], "=") || index+1 >= len(rest) || strings.HasPrefix(rest[index+1], "--") {
		return 0
	}
	return 1
}

func (r *Registry) parseFlag(cmd contracts.Cmd, rest []string, index int, input contracts.Input) (int, error) {
	typed, inline, isInline := strings.Cut(strings.TrimPrefix(rest[index], "--"), "=")
	name, param, ok := flagParam(cmd, typed)
	if !ok {
		return 0, usageFailure(r.messages, errUnknownFlag, clitext.Params{clitext.ParamCommand: strings.Join(cmd.Path, " "), clitext.ParamName: typed})
	}
	if isInline {
		input.Args[name] = inline
		return 0, nil
	}
	switch {
	case index+1 < len(rest) && !strings.HasPrefix(rest[index+1], "--"):
		input.Args[name] = rest[index+1]
		return 1, nil
	case param.Required || param.ValueRequired:
		return 0, usageFailure(r.messages, errFlagNeedsValue, clitext.Params{clitext.ParamCommand: strings.Join(cmd.Path, " "), clitext.ParamName: name})
	default:
		input.Args[name] = "true"
		return 0, nil
	}
}

func (r *Registry) missingRequired(path []string, params []contracts.Param, args map[string]string) error {
	for _, param := range params {
		if !param.Required {
			continue
		}
		if _, ok := args[param.Name]; !ok {
			return usageFailure(r.messages, errMissingRequired, clitext.Params{clitext.ParamCommand: key(path), clitext.ParamName: param.Name})
		}
	}
	return nil
}

// Specs returns every registered command's shape, sorted by path, with its help texts rendered in lang.
func (r *Registry) Specs(lang i18n.Language) ([]contracts.Spec, error) {
	translator := r.messages.For(lang)
	if err := translator.Err(); err != nil {
		return nil, err
	}
	var failures []error
	commands := r.Commands()
	treeTools := r.treeTools()
	effects := r.effectsByKey()
	out := make([]contracts.Spec, 0, len(commands))
	for index := range commands {
		cmd := commands[index]
		help, err := r.commandHelpText(translator, cmd)
		if err != nil {
			failures = append(failures, fmt.Errorf("command %q: %w", key(cmd.Path), err))
		}
		params, err := r.localizedParams(translator, cmd)
		if err != nil {
			failures = append(failures, fmt.Errorf("command %q: %w", key(cmd.Path), err))
		}
		out = append(out, contracts.Spec{Path: cmd.Path, Help: help, Params: params, Effect: effects[key(cmd.Path)], Tool: treeTools[key(cmd.Path)], Access: accessPointer(cmd.Access), Bound: cmd.BoundOrDefault()})
	}
	sort.Slice(out, func(i, j int) bool { return key(out[i].Path) < key(out[j].Path) })
	return out, errors.Join(failures...)
}

func (r *Registry) treeTools() map[string]bool {
	tools := make(map[string]bool)
	for _, spec := range r.tree.Specs() {
		if spec.Tool {
			tools[key(spec.Path)] = true
		}
	}
	return tools
}

func (r *Registry) effectsByKey() map[string]contracts.Effect {
	effects := make(map[string]contracts.Effect)
	for _, spec := range r.tree.Specs() {
		effects[key(spec.Path)] = spec.Effect
	}
	return effects
}

func accessPointer(access contracts.Access) *contracts.Access {
	if !access.Valid() {
		return nil
	}
	return &access
}

// AccessOf returns the declared access of the command at path, or nil when it declares none.
func (r *Registry) AccessOf(path []string) *contracts.Access {
	cmd, _ := r.commandAt(path)
	return accessPointer(cmd.Access)
}

// MarkCatalogFamily records that the commands of family take their help keys from the catalog of the connector
// that owns it, so their keys are rendered from that catalog and not checked against the keys herrscher declares.
func (r *Registry) MarkCatalogFamily(family string) {
	if r.catalogs == nil {
		r.catalogs = make(map[string]bool)
	}
	r.catalogs[family] = true
}

func (r *Registry) catalogOwned(path []string) bool {
	return len(path) > 0 && (r.Contributed(path) || r.catalogs[path[0]])
}

func (r *Registry) helpKey(path []string, raw string) (clitext.Key, error) {
	key, err := clitext.DeclaredKey(raw)
	if err == nil || !r.catalogOwned(path) {
		return key, err
	}
	return clitext.ExternalKey(raw), nil
}

func (r *Registry) helpText(translator *clitext.Translator, path []string, helpKey string) (string, error) {
	if helpKey == "" {
		return "", nil
	}
	key, err := r.helpKey(path, helpKey)
	if err != nil {
		return "", err
	}
	return translator.Render(key, r.helpParams[key])
}

func (r *Registry) checkParamText(texts clitext.HostTexts, path []string, raw string) error {
	if raw == "" {
		return errMissingKey
	}
	key, err := r.helpKey(path, raw)
	if err != nil {
		return err
	}
	return r.checkHelpText(texts, path, key)
}

func (r *Registry) checkHelpText(texts clitext.HostTexts, path []string, key clitext.Key) error {
	if _, err := clitext.DeclaredKey(string(key)); err == nil || !r.catalogOwned(path) {
		return checkUntexted(texts, key)
	}
	missing, err := r.messages.Untexted(key)
	if err != nil {
		return fmt.Errorf("%w %q %w", errUntextKey, key, err)
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w %q %v", errUntextKey, key, missing)
	}
	for lang := range texts {
		if _, err := r.messages.For(lang).Render(key, r.helpParams[key]); err != nil {
			return fmt.Errorf("%w %q %w", errUntextKey, key, err)
		}
	}
	return nil
}

func (r *Registry) mountedHelpKey(path []string, declared string) (clitext.Key, error) {
	if declared == "" {
		return clitext.CommandHelpKey(path), nil
	}
	return r.helpKey(path, declared)
}

func (r *Registry) commandHelpText(translator *clitext.Translator, cmd contracts.Cmd) (string, error) {
	if _, mounted := r.Index().Mounted(cmd.Path); mounted {
		key, err := r.mountedHelpKey(cmd.Path, cmd.Help)
		if err != nil {
			return "", err
		}
		return translator.Render(key, r.helpParams[key])
	}
	return r.helpText(translator, cmd.Path, cmd.Help)
}

func (r *Registry) shown(path []string, name string) contracts.Shown {
	switch command := key(path); {
	case r.secrets[command][name]:
		return contracts.ShownSecret
	case r.credentials[command][name]:
		return contracts.ShownCredentialURL
	case r.commands[command][name]:
		return contracts.ShownCommand
	default:
		return contracts.ShownPlain
	}
}

func (r *Registry) localizedParams(translator *clitext.Translator, cmd contracts.Cmd) ([]contracts.SpecParam, error) {
	if len(cmd.Params) == 0 {
		return nil, nil
	}
	var failures []error
	out := make([]contracts.SpecParam, 0, len(cmd.Params))
	for _, param := range cmd.Params {
		help, err := r.helpText(translator, cmd.Path, param.Help)
		if err != nil {
			failures = append(failures, fmt.Errorf("param %q: %w", param.Name, err))
		}
		out = append(out, contracts.SpecParam{Name: param.Name, Help: help, Required: param.Required, Value: param.ValueRequired, Shown: r.shown(cmd.Path, param.Name)})
	}
	return out, errors.Join(failures...)
}

// Help renders one usage line per command, sorted by path, for the root help, with its help text rendered in lang.
func (r *Registry) Help(lang i18n.Language) (string, error) {
	translator := r.messages.For(lang)
	if err := translator.Err(); err != nil {
		return "", err
	}
	var failures []error
	commands := r.Commands()
	lines := make([]string, 0, len(commands))
	for index := range commands {
		cmd := commands[index]
		var line strings.Builder
		line.WriteString("  " + strings.Join(cmd.Path, " "))
		for _, param := range cmd.Params {
			switch {
			case param.Required:
				line.WriteString(" --" + param.Name + " <" + param.Name + ">")
			case param.ValueRequired:
				line.WriteString(" [--" + param.Name + " <" + param.Name + ">]")
			default:
				line.WriteString(" [--" + param.Name + "]")
			}
		}
		help, err := r.commandHelpText(translator, cmd)
		if err != nil {
			failures = append(failures, fmt.Errorf("command %q: %w", key(cmd.Path), err))
		}
		if help != "" {
			line.WriteString(": " + help)
		}
		lines = append(lines, line.String())
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n"), errors.Join(failures...)
}

// Data wraps the output of a text handler as a Result.
func Data(text string, err error) (contracts.Result, error) {
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(text), nil
}

func orEnglish(lang i18n.Language) i18n.Language {
	if lang == 0 {
		return i18n.English
	}
	return lang
}

// PhrasedError is an error whose message the host already wrote in the operator's language, so Localize keeps it over any notice in its chain.
type PhrasedError interface {
	error
	Phrased()
}

type renderedError struct {
	text string
	err  error
}

func (e renderedError) Error() string { return e.text }

func (e renderedError) Unwrap() error { return e.err }

// Localize returns err with its notice rendered in lang, or err itself when it carries none.
func Localize(messages *clitext.Messages, err error, lang i18n.Language) error {
	if stopped, ok := errors.AsType[stoppedError](err); ok {
		return stoppedError{cause: Localize(messages, stopped.cause, lang), result: stopped.result}
	}
	if usage, ok := isUsage(err); ok {
		return localizedUsage(usage, err, lang)
	}
	if _, phrased := errors.AsType[PhrasedError](err); phrased {
		return err
	}
	if keyed, isKeyed := clitext.RootKeyed(err); isKeyed {
		return localizeKeyed(messages, err, keyed, orEnglish(lang))
	}
	var noticed contracts.NoticeError
	if err == nil || !errors.As(err, &noticed) {
		return err
	}
	text, renderErr := renderNoticeText(messages, noticed.Notice(), keptBranchOf(err), orEnglish(lang))
	if renderErr != nil {
		return err
	}
	return renderedError{text: text, err: err}
}

func localizeKeyed(messages *clitext.Messages, err error, keyed localized.Keyed, lang i18n.Language) error {
	key, params := keyed.MessageKey(), keyed.MessageParams()
	if _, textErr := messages.Text(lang, key, params); textErr != nil {
		return err
	}
	return messages.Failure(lang, err, key, params)
}

// KeptBranchError is a refusal that leaves a branch in place, which its rendering names.
type KeptBranchError interface {
	error
	KeptBranch() string
}

func keptBranchOf(err error) string {
	if kept, ok := errors.AsType[KeptBranchError](err); ok {
		return kept.KeptBranch()
	}
	return ""
}

func renderNoticeText(messages *clitext.Messages, notice contracts.Notice, keptBranch string, lang i18n.Language) (string, error) {
	text, err := contracts.NewRenderer().Render(lang, notice)
	if err != nil || notice.Code != contracts.CodeSessionCloseDirty || keptBranch == "" {
		return text, err
	}
	kept, err := messages.Text(lang, clitext.SessionCloseBranchKept, clitext.Params{clitext.ParamBranch: keptBranch})
	if err != nil {
		return "", err
	}
	return text + "\n" + kept, nil
}

// Plain renders res or err as the English text a text-only caller expects.
func Plain(res contracts.Result, err error) (string, error) {
	return Render(clitext.NewMessages(), res, err, false, i18n.English)
}
