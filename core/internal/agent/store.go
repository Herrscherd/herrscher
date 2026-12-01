package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const defaultUserBudget = 1500

// Store owns the directory holding every agent home: <root>/<name>/.
type Store struct {
	root       string
	userBudget int
	mu         sync.Mutex
}

// NewStore returns a Store rooted at root (created lazily on first Create).
func NewStore(root string) *Store { return &Store{root: root, userBudget: defaultUserBudget} }

// SetUserBudget overrides the per-agent USER.md rune budget. A value <= 0
// disables the check (see contracts.EnforceBudget).
func (s *Store) SetUserBudget(runes int) { s.userBudget = runes }

// UserBudgetFromEnv parses AGENT_USER_BUDGET via get (os.Getenv in production).
// It returns (0, false) when the variable is unset or not an integer, so the
// caller keeps the default budget; a valid value (including 0, which disables
// the check) returns (n, true).
func UserBudgetFromEnv(get func(string) string) (int, bool) {
	value := get("AGENT_USER_BUDGET")
	if value == "" {
		return 0, false
	}
	count, err := strconv.Atoi(value)
	if err != nil {
		return 0, false
	}
	return count, true
}

// Root returns the directory under which agent homes live.
func (s *Store) Root() string { return s.root }

// CreateSpec declares a new agent. Soul is the persona text (SOUL.md); MCP is an
// optional stdio MCP server command line ("neublox serve --project {{WORKTREE}}")
// whose first token names the server and is its command.
type CreateSpec struct {
	Name          string
	Soul          string
	User          string
	MCP           string
	Backend       string
	Cmd           string
	Host          string
	Tags          []string
	DeferredTools bool
}

const switchOn = "on"

const defaultSoul = `# Companion

You are a durable companion agent. You keep working on this project across
sessions, remember what matters, and act carefully inside your worktree.
`

type mcpServer struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
}

type mcpConfig struct {
	MCPServers map[string]mcpServer `json:"mcpServers"`
}

func parseMCP(cmdline string) (string, mcpServer, bool) {
	fields := strings.Fields(cmdline)
	if len(fields) == 0 {
		return "", mcpServer{}, false
	}
	return fields[0], mcpServer{Type: "stdio", Command: fields[0], Args: fields[1:]}, true
}

func buildSettings(serverName string) ([]byte, error) {
	var allow []string
	if serverName != "" {
		allow = append(allow, "mcp__"+serverName+"__*")
	}
	allow = append(allow, "Bash", "Edit", "Write")
	type perms struct {
		DefaultMode string   `json:"defaultMode"`
		Allow       []string `json:"allow"`
	}
	type cfg struct {
		EnableAllProjectMCPServers bool  `json:"enableAllProjectMcpServers"`
		Permissions                perms `json:"permissions"`
	}
	return json.MarshalIndent(cfg{
		EnableAllProjectMCPServers: true,
		Permissions:                perms{DefaultMode: "acceptEdits", Allow: allow},
	}, "", "  ")
}

func validateName(name string) bool {
	return name != "" && name != "." && !strings.ContainsAny(name, `/\`) && !strings.Contains(name, "..")
}

func readTags(home string) []string {
	buf, err := os.ReadFile(filepath.Join(home, tagsFile))
	if err != nil {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	for _, tok := range strings.Fields(strings.ReplaceAll(string(buf), ",", " ")) {
		lowered := strings.ToLower(tok)
		if !seen[lowered] {
			seen[lowered] = true
			out = append(out, lowered)
		}
	}
	return out
}

func readBackend(home string) string {
	buf, err := os.ReadFile(filepath.Join(home, backendFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(buf))
}

func readModel(home string) string {
	buf, err := os.ReadFile(filepath.Join(home, modelFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(buf))
}

// WorkerModelsReason names why a worker-models line is refused.
type WorkerModelsReason string

// The reasons a worker-models line can be refused.
const (
	WorkerModelsMissingSeparator WorkerModelsReason = "missing-separator"
	WorkerModelsInvalidRole      WorkerModelsReason = "invalid-role"
	WorkerModelsInvalidModel     WorkerModelsReason = "invalid-model"
	WorkerModelsDuplicateRole    WorkerModelsReason = "duplicate-role"
)

// WorkerModelsError reports a worker-models file that cannot be used. A malformed
// line names its Line and Reason; a file that cannot be read carries its Err.
type WorkerModelsError struct {
	Path   string
	Line   int
	Reason WorkerModelsReason
	Err    error
}

func (e *WorkerModelsError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("worker-models %s: %v", e.Path, e.Err)
	}
	return fmt.Sprintf("worker-models %s line %d: %s", e.Path, e.Line, e.Reason)
}

func (e *WorkerModelsError) Unwrap() error {
	return e.Err
}

func readWorkerModels(home string) (map[string]string, error) {
	path := filepath.Join(home, workerModelsFile)
	buf, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return absentWorkerModels(path)
	}
	if err != nil {
		return nil, &WorkerModelsError{Path: path, Err: unreadableWorkerModels(path, err)}
	}
	return parseWorkerModels(path, string(buf))
}

func absentWorkerModels(path string) (map[string]string, error) {
	if info, statErr := os.Lstat(path); statErr == nil && info.Mode()&fs.ModeSymlink != 0 {
		return nil, &WorkerModelsError{Path: path, Err: ErrWorkerModelsDanglingLink}
	}
	return make(map[string]string), nil
}

func unreadableWorkerModels(path string, readErr error) error {
	info, statErr := os.Stat(path)
	if statErr == nil && info.IsDir() {
		return fmt.Errorf("%w: %w", ErrWorkerModelsIsDirectory, readErr)
	}
	return readErr
}

func parseWorkerModels(path, content string) (map[string]string, error) {
	var models map[string]string
	for index, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		refuse := func(reason WorkerModelsReason) error {
			return &WorkerModelsError{Path: path, Line: index + 1, Reason: reason}
		}
		role, model, found := strings.Cut(line, "=")
		if !found {
			return nil, refuse(WorkerModelsMissingSeparator)
		}
		role, model = strings.TrimSpace(role), strings.TrimSpace(model)
		if !validRoleName(role) {
			return nil, refuse(WorkerModelsInvalidRole)
		}
		if !validModelName(model) {
			return nil, refuse(WorkerModelsInvalidModel)
		}
		if _, duplicate := models[role]; duplicate {
			return nil, refuse(WorkerModelsDuplicateRole)
		}
		if models == nil {
			models = make(map[string]string)
		}
		models[role] = model
	}
	return models, nil
}

func validModelName(model string) bool {
	return model != "" && !strings.Contains(model, "=") && !strings.ContainsFunc(model, unicode.IsSpace)
}

func validRoleName(role string) bool {
	for position, char := range role {
		letter := char >= 'a' && char <= 'z'
		digitOrDash := position > 0 && (char >= '0' && char <= '9' || char == '-')
		if !letter && !digitOrDash {
			return false
		}
	}
	return role != ""
}

func readCmd(home string) string {
	buf, err := os.ReadFile(filepath.Join(home, cmdFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(buf))
}

func readAccount(home string) string {
	buf, err := os.ReadFile(filepath.Join(home, accountFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(buf))
}

func readRTK(home string) bool {
	return readSwitch(home, rtkFile)
}

func readSwitch(home, name string) bool {
	buf, err := os.ReadFile(filepath.Join(home, name))
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(string(buf)), switchOn)
}

func readContextDeltaValue(home string) string {
	buf, err := os.ReadFile(filepath.Join(home, ContextDeltaFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(buf))
}

func parseContextDelta(value string) ContextDelta {
	switch strings.ToLower(value) {
	case "on", "1", "true", "yes":
		return ContextDeltaOn
	case "off", "0", "false", "no":
		return ContextDeltaOff
	case "":
		return ContextDeltaInherit
	}
	return ContextDeltaUnknown
}

func readAgent(name, home string) Agent {
	value := readContextDeltaValue(home)
	workerModels, workerModelsErr := readWorkerModels(home)
	return Agent{Name: name, Home: home, Tags: readTags(home), Backend: readBackend(home), Cmd: readCmd(home), Model: readModel(home), WorkerModels: workerModels, WorkerModelsErr: workerModelsErr, Host: readHost(home), Account: readAccount(home), RTK: readRTK(home), DeferredTools: readSwitch(home, deferredToolsFile), ContextDelta: parseContextDelta(value), ContextDeltaValue: value}
}

func readHost(home string) string {
	buf, err := os.ReadFile(filepath.Join(home, hostFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(buf))
}

// Create writes a new agent home and seeds its source files. It errors if
// the name is unsafe or the agent already exists.
func (s *Store) Create(spec CreateSpec) (Agent, error) {
	name := spec.Name
	if !validateName(name) {
		return Agent{}, &InvalidNameError{Name: name}
	}
	home := filepath.Join(s.root, name)
	if err := os.MkdirAll(s.root, dirMode); err != nil {
		return Agent{}, fmt.Errorf("create agents root: %w", err)
	}
	if err := os.Mkdir(home, dirMode); err != nil {
		if os.IsExist(err) {
			return Agent{}, &ExistsError{Name: name}
		}
		return Agent{}, fmt.Errorf("create agent home: %w", err)
	}
	created := false
	defer func() {
		if !created {
			if err := os.RemoveAll(home); err != nil {
				fmt.Fprintf(os.Stderr, "herrscher: remove agent home %q failed: %v\n", home, err)
			}
		}
	}()

	files, err := seedFiles(spec)
	if err != nil {
		return Agent{}, err
	}
	for _, file := range files {
		if err := os.WriteFile(filepath.Join(home, file.name), file.data, fileMode); err != nil {
			return Agent{}, fmt.Errorf("write %s: %w", file.name, err)
		}
	}
	created = true
	return Agent{Name: name, Home: home, Backend: spec.Backend, Cmd: spec.Cmd, Host: spec.Host, Tags: readTags(home)}, nil
}

type seedFile struct {
	name string
	data []byte
}

func seedFiles(spec CreateSpec) ([]seedFile, error) {
	soul := spec.Soul
	if soul == "" {
		soul = defaultSoul
	}
	serverName := ""
	servers := make(map[string]mcpServer)
	if srvName, srv, ok := parseMCP(spec.MCP); ok {
		serverName = srvName
		servers[srvName] = srv
	}
	mcpBuf, err := json.MarshalIndent(mcpConfig{MCPServers: servers}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("render mcp.json: %w", err)
	}
	settingsBuf, err := buildSettings(serverName)
	if err != nil {
		return nil, fmt.Errorf("render settings.json: %w", err)
	}
	tags := ""
	if len(spec.Tags) > 0 {
		tags = strings.Join(spec.Tags, " ") + "\n"
	}
	files := []seedFile{{soulFile, []byte(soul)}, {mcpFile, mcpBuf}, {settingsFile, settingsBuf}}
	files = append(files, optionalSeed(userFile, spec.User)...)
	files = append(files, optionalSeed(backendFile, spec.Backend)...)
	files = append(files, optionalSeed(cmdFile, spec.Cmd)...)
	files = append(files, optionalSeed(hostFile, spec.Host)...)
	files = append(files, optionalSeed(tagsFile, tags)...)
	if spec.DeferredTools {
		files = append(files, seedFile{deferredToolsFile, []byte(switchOn)})
	}
	return files, nil
}

func optionalSeed(name, value string) []seedFile {
	if value == "" {
		return nil
	}
	return []seedFile{{name, []byte(value)}}
}

// SetSoul overwrites <home>/SOUL.md for an existing agent. It never creates a
// home. An absent agent is an error (callers seed via Create). Homes are the
// source of truth; an edited soul applies to the next session materialized.
func (s *Store) SetSoul(name, soul string) error {
	if !validateName(name) {
		return &InvalidNameError{Name: name}
	}
	home := filepath.Join(s.root, name)
	if info, err := os.Stat(home); err != nil || !info.IsDir() {
		return &NotFoundError{Name: name}
	}
	return os.WriteFile(filepath.Join(home, soulFile), []byte(soul), fileMode)
}

// SetUser overwrites <home>/USER.md for an existing agent, rejecting content
// over the store's user budget (contracts.EnforceBudget) before touching disk.
// It never creates a home. An absent agent is an error.
func (s *Store) SetUser(name, text string) error {
	if !validateName(name) {
		return &InvalidNameError{Name: name}
	}
	home := filepath.Join(s.root, name)
	if info, err := os.Stat(home); err != nil || !info.IsDir() {
		return &NotFoundError{Name: name}
	}
	if err := contracts.EnforceBudget("user:"+name, text, s.userBudget); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(home, userFile), []byte(text), fileMode)
}

// SetDeferredTools turns the deferred tool search of an existing agent on or off.
func (s *Store) SetDeferredTools(name string, enabled bool) error {
	if !validateName(name) {
		return &InvalidNameError{Name: name}
	}
	home := filepath.Join(s.root, name)
	if info, err := os.Stat(home); err != nil || !info.IsDir() {
		return &NotFoundError{Name: name}
	}
	path := filepath.Join(home, deferredToolsFile)
	if !enabled {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return os.WriteFile(path, []byte(switchOn), fileMode)
}

// Get returns the agent named name, or false if no such home directory exists.
func (s *Store) Get(name string) (Agent, bool) {
	if !validateName(name) {
		return Agent{}, false
	}
	home := filepath.Join(s.root, name)
	info, err := os.Stat(home)
	if err != nil || !info.IsDir() {
		return Agent{}, false
	}
	return readAgent(name, home), true
}

// List returns every agent home under the store root, sorted by name. A missing
// root yields an empty list (no agents created yet).
func (s *Store) List() ([]Agent, error) {
	names, err := s.names()
	if err != nil {
		return nil, err
	}
	var out []Agent
	for _, name := range names {
		home := filepath.Join(s.root, name)
		out = append(out, readAgent(name, home))
	}
	return out, nil
}

func (s *Store) names() ([]string, error) {
	entries, err := os.ReadDir(s.root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}
