package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const defaultUserBudget = 1500

// Store owns the directory holding every agent home: <root>/<name>/.
type Store struct {
	root       string
	userBudget int
	mu         sync.Mutex
	ledgers    map[string]*bots.Ledger
}

// NewStore returns a Store rooted at root (created lazily on first Create).
func NewStore(root string) *Store { return &Store{root: root, userBudget: defaultUserBudget} }

// SetUserBudget overrides the rune budget of the USER.md every agent shares. A value <= 0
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
	Name    string
	Soul    string
	Backend string
	Cmd     string
	Host    string
	Tags    []string
}

const defaultSoul = `# Companion

You are a durable companion agent. You keep working on this project across
sessions, remember what matters, and act carefully inside your worktree.
`

func buildSettings() ([]byte, error) {
	allow := []string{"Bash", "Edit", "Write"}
	type perms struct {
		DefaultMode string   `json:"defaultMode"`
		Allow       []string `json:"allow"`
	}
	type cfg struct {
		Permissions perms `json:"permissions"`
	}
	return json.MarshalIndent(cfg{
		Permissions: perms{DefaultMode: "acceptEdits", Allow: allow},
	}, "", "  ")
}

func validateName(name string) bool {
	return name != "" && !strings.HasPrefix(name, ".") && name != userFile && !strings.ContainsAny(name, `/\`) && !strings.Contains(name, "..")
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
	buf, err := os.ReadFile(filepath.Join(home, rtkFile))
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(string(buf)), "on")
}

func readTrimmed(home, file string) string {
	buf, err := os.ReadFile(filepath.Join(home, file))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(buf))
}

// ParseSwitch reads a switch value written in a per-agent file or in the environment. It ignores surrounding spaces and case, and returns SwitchUnknown for a value it does not know.
func ParseSwitch(value string) Switch {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "on", "1", "true", "yes":
		return SwitchOn
	case "off", "0", "false", "no":
		return SwitchOff
	case "":
		return SwitchInherit
	}
	return SwitchUnknown
}

func readAgent(name, home string) Agent {
	value := readTrimmed(home, ContextDeltaFile)
	stable := readTrimmed(home, StablePrefixFile)
	workerModels, workerModelsErr := readWorkerModels(home)
	visibility, visibilityErr := readVisibility(home)
	return Agent{Visibility: visibility, VisibilityErr: visibilityErr, Name: name, Home: home, Tags: readTags(home), Backend: readBackend(home), Cmd: readCmd(home), Model: readModel(home), WorkerModels: workerModels, WorkerModelsErr: workerModelsErr, Host: readHost(home), Account: readAccount(home), RTK: readRTK(home), ContextDelta: ParseSwitch(value), ContextDeltaValue: value, StablePrefix: ParseSwitch(stable), StablePrefixValue: stable, Description: readTrimmed(home, descriptionFile), Color: readTrimmed(home, colorFile), Avatar: readTrimmed(home, avatarFile), AvatarFrame: readAvatarFrame(home), Language: readTrimmed(home, languageFile), CreatedAt: readCreatedAt(home), AccountFallback: ParseSwitch(readTrimmed(home, accountFallbackFile)), FallbackVendor: readTrimmed(home, fallbackVendorFile), FallbackModel: readTrimmed(home, fallbackModelFile), SessionCostBudget: readCostBudget(home)}
}

func readVisibility(home string) (Visibility, error) {
	buf, err := os.ReadFile(filepath.Join(home, visibilityFile))
	if errors.Is(err, fs.ErrNotExist) {
		return VisibilityEveryone(), nil
	}
	if err != nil {
		return VisibilityOwner(), fmt.Errorf("read %s: %w", visibilityFile, err)
	}
	visibility, err := ParseVisibility(string(buf))
	if err != nil {
		return VisibilityOwner(), err
	}
	return visibility, nil
}

func readCostBudget(home string) float64 {
	dollars, err := strconv.ParseFloat(readTrimmed(home, costBudgetFile), 64)
	if err != nil || dollars < 0 || math.IsInf(dollars, 0) || math.IsNaN(dollars) {
		return 0
	}
	return dollars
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
		if err := atomicfile.Write(filepath.Join(home, file.name), file.data, fileMode); err != nil {
			return Agent{}, fmt.Errorf("write %s: %w", file.name, err)
		}
	}
	created = true
	return Agent{Name: name, Home: home, Backend: spec.Backend, Cmd: spec.Cmd, Host: spec.Host, Tags: readTags(home), CreatedAt: readCreatedAt(home)}, nil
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
	settingsBuf, err := buildSettings()
	if err != nil {
		return nil, fmt.Errorf("render settings.json: %w", err)
	}
	tags := ""
	if len(spec.Tags) > 0 {
		tags = strings.Join(spec.Tags, " ") + "\n"
	}
	now := time.Now()
	history, err := encodeSoulHistory(appendSoulVersion(nil, soul, now))
	if err != nil {
		return nil, err
	}
	createdAt := now.UTC().Format(time.RFC3339) + "\n"
	files := []seedFile{{soulFile, []byte(soul)}, {settingsFile, settingsBuf}, {soulHistoryFile, history}, {createdAtFile, []byte(createdAt)}}
	files = append(files, optionalSeed(backendFile, spec.Backend)...)
	files = append(files, optionalSeed(cmdFile, spec.Cmd)...)
	files = append(files, optionalSeed(hostFile, spec.Host)...)
	files = append(files, optionalSeed(tagsFile, tags)...)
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
	s.mu.Lock()
	defer s.mu.Unlock()
	home := filepath.Join(s.root, name)
	if info, err := os.Stat(home); err != nil || !info.IsDir() {
		return &NotFoundError{Name: name}
	}
	if err := recordSoul(home, soul, time.Now()); err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(home, soulFile), []byte(soul), fileMode)
}

// Soul returns the persona text of an existing agent, read from <home>/SOUL.md.
// An agent whose SOUL.md is missing has an empty persona.
func (s *Store) Soul(name string) (string, error) {
	if !validateName(name) {
		return "", &InvalidNameError{Name: name}
	}
	home := filepath.Join(s.root, name)
	if info, err := os.Stat(home); err != nil || !info.IsDir() {
		return "", &NotFoundError{Name: name}
	}
	return readSoul(home)
}

func readSoul(home string) (string, error) {
	buf, err := os.ReadFile(filepath.Join(home, soulFile))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", soulFile, err)
	}
	return string(buf), nil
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
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}
