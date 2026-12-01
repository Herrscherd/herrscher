package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// CurrentFormat is the version of the state file this build writes.
const CurrentFormat = 1

// BindingDeferredError reports a session with a channel and no gateway binding met by a migration that leaves binding
// to serve, the one command that builds the gateways the daemon serves.
type BindingDeferredError struct {
	Session string
}

func (e *BindingDeferredError) Error() string {
	return fmt.Sprintf("session %q carries a channel but no gateway binding, and only serve binds it", e.Session)
}

// GatewaysUnbuiltError reports a session with a channel and no gateway binding while configured channel gateways
// did not build, so binding it now would leave them out for good.
type GatewaysUnbuiltError struct {
	Session  string
	Gateways []string
}

func (e *GatewaysUnbuiltError) Error() string {
	return fmt.Sprintf("session %q carries a channel but no gateway binding, and the configured gateways %s did not build", e.Session, strings.Join(e.Gateways, ", "))
}

// NewerFormatError reports a state file written by a newer build than this one.
type NewerFormatError struct {
	Path      string
	Found     int
	Supported int
}

func (e *NewerFormatError) Error() string {
	return fmt.Sprintf("state file %s has format %d, this build reads up to format %d", e.Path, e.Found, e.Supported)
}

// FormatChangeKind names one kind of change a format migration makes.
type FormatChangeKind string

const (
	// ChangeWorkspaceFromRepo reports the old repo field copied into the workspace.
	ChangeWorkspaceFromRepo FormatChangeKind = "workspace_from_repo"
	// ChangeRepoDropped reports the old repo field dropped because a workspace already applies.
	ChangeRepoDropped FormatChangeKind = "repo_dropped"
	// ChangeGatewaysBound reports a session given the gateway binding it was implicitly using.
	ChangeGatewaysBound FormatChangeKind = "gateways_bound"
	// ChangeSessionDormant reports a session with a channel no built channel gateway serves, kept with an empty binding.
	ChangeSessionDormant FormatChangeKind = "session_dormant"
)

// FormatChange is one change a format migration made, as announced to the operator.
type FormatChange struct {
	Kind    FormatChangeKind
	Session string
	Value   string
}

// Relocation is where a session's worktree and working directory now live.
type Relocation struct {
	Worktree string
	Dir      string
}

// FormatMigration carries the decisions the platform-blind state cannot take alone.
type FormatMigration struct {
	InstanceID      string
	DefaultGateways []string
	UnbuiltGateways []string
	DefersBinding   bool
	ConfigWorkspace string
	Relocated       map[string]Relocation
}

type legacyFields struct {
	repo string
}

type stateFields State

type stateFile struct {
	*stateFields

	Repo string `json:"repo,omitempty"`
}

func (s *State) decode(buf []byte) error {
	s.Format = 0
	file := stateFile{stateFields: (*stateFields)(s)}
	if err := json.Unmarshal(buf, &file); err != nil {
		return err
	}
	if s.Format > CurrentFormat {
		return &NewerFormatError{Path: s.path, Found: s.Format, Supported: CurrentFormat}
	}
	s.legacy.repo = file.Repo
	return nil
}

func (s *State) encodeLocked() ([]byte, error) {
	return json.MarshalIndent(stateFile{stateFields: (*stateFields)(s), Repo: s.legacy.repo}, "", "  ")
}

// Path returns the file this state is bound to.
func (s *State) Path() string { return s.path }

// Outdated reports whether the state was read from a file of an older format.
func (s *State) Outdated() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Format < CurrentFormat
}

const terminalGateway = "terminal"

func needsGatewayBinding(sess Session) bool {
	return len(sess.Gateways) == 0 && sess.ChannelID != ""
}

func terminalChannel(sess Session) bool {
	return strings.HasPrefix(sess.ChannelID, terminalGateway+"/")
}

// CheckMigration refuses a migration the state cannot carry out with what it is given, before anything is touched.
func (s *State) CheckMigration(migration FormatMigration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.checkMigrationLocked(migration)
}

// Backup copies the file this outdated state was read from next to it, under a name no earlier copy holds, and returns
// that name. A state a stopped migration pinned already names its copy: while that copy is there it is returned and no
// other is written, since the file now holds what the migration changed.
func (s *State) Backup() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.backupLocked()
}

// PinMigration writes the instance id of a starting format migration into the state, in the format it was read with,
// together with the copy [State.Backup] took, so a migration stopped partway starts again with the same id and names
// that same copy.
func (s *State) PinMigration(instanceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if instanceID == "" {
		return errNoInstanceID
	}
	s.InstanceID = instanceID
	s.MigrationBackup = s.backupPath
	return s.saveLocked()
}

// MigrateFormat brings an outdated state whose instance id is pinned to CurrentFormat, keeps a copy of the old file
// next to it, writes the new one atomically and lists every change.
func (s *State) MigrateFormat(migration FormatMigration) ([]FormatChange, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Format >= CurrentFormat {
		return nil, nil
	}
	if s.InstanceID == "" {
		return nil, errNoInstanceID
	}
	if err := s.checkMigrationLocked(migration); err != nil {
		return nil, err
	}
	if _, err := s.backupLocked(); err != nil {
		return nil, err
	}
	changes := s.migrateWorkspaceLocked(migration.ConfigWorkspace)
	changes = append(changes, s.migrateSessionsLocked(migration)...)
	s.Format = CurrentFormat
	s.MigrationBackup = ""
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return changes, nil
}

func (s *State) checkMigrationLocked(migration FormatMigration) error {
	if s.InstanceID == "" && migration.InstanceID == "" {
		return errNoInstanceID
	}
	for idx := range s.Sessions {
		if !needsGatewayBinding(s.Sessions[idx]) || terminalChannel(s.Sessions[idx]) {
			continue
		}
		if migration.DefersBinding {
			return &BindingDeferredError{Session: s.Sessions[idx].Name}
		}
		if len(migration.UnbuiltGateways) > 0 {
			return &GatewaysUnbuiltError{Session: s.Sessions[idx].Name, Gateways: slices.Clone(migration.UnbuiltGateways)}
		}
	}
	return nil
}

var errNoInstanceID = errors.New("a format migration needs a pinned instance id")

// BackupMissingError reports that the copy of the old file a pinned migration names is gone.
type BackupMissingError struct {
	Path string
	File string
}

func (e *BackupMissingError) Error() string {
	return "state " + e.Path + " names " + e.File + " as its copy of the old file, and that copy is gone"
}

func (s *State) backupLocked() (string, error) {
	if s.backupPath != "" || s.original == nil {
		return s.backupPath, nil
	}
	if s.MigrationBackup != "" {
		kept, err := pathTaken(s.MigrationBackup)
		if err != nil {
			return "", err
		}
		if !kept {
			return "", &BackupMissingError{Path: s.path, File: s.MigrationBackup}
		}
		s.backupPath = s.MigrationBackup
		return s.backupPath, nil
	}
	target, err := s.freeBackupPathLocked()
	if err != nil {
		return "", err
	}
	tmp := target + ".tmp"
	if err := s.writeFile(tmp, s.original, privateFileMode); err != nil {
		return "", errors.Join(err, removeIfPresent(tmp))
	}
	if err := os.Rename(tmp, target); err != nil {
		return "", errors.Join(err, removeIfPresent(tmp))
	}
	s.backupPath = target
	return target, nil
}

func (s *State) freeBackupPathLocked() (string, error) {
	for copyNumber := 1; ; copyNumber++ {
		candidate := backupName(s.path, copyNumber)
		taken, err := pathTaken(candidate)
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}
}

func backupName(path string, copyNumber int) string {
	if copyNumber == 1 {
		return fmt.Sprintf("%s.before-format-%d.bak", path, CurrentFormat)
	}
	return fmt.Sprintf("%s.before-format-%d.%d.bak", path, CurrentFormat, copyNumber)
}

func pathTaken(path string) (bool, error) {
	_, err := os.Lstat(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (s *State) migrateWorkspaceLocked(configWorkspace string) []FormatChange {
	repo := s.legacy.repo
	if repo == "" {
		return nil
	}
	s.legacy.repo = ""
	if s.Workspace != "" || configWorkspace != "" {
		return []FormatChange{{Kind: ChangeRepoDropped, Value: repo}}
	}
	s.Workspace = repo
	return []FormatChange{{Kind: ChangeWorkspaceFromRepo, Value: repo}}
}

func (s *State) migrateSessionsLocked(migration FormatMigration) []FormatChange {
	var changes []FormatChange
	for idx := range s.Sessions {
		sess := &s.Sessions[idx]
		if needsGatewayBinding(*sess) {
			changes = append(changes, bindLegacySession(sess, migration.DefaultGateways))
		}
		if moved, ok := migration.Relocated[sess.Name]; ok {
			sess.Worktree, sess.Dir = moved.Worktree, moved.Dir
		}
	}
	return changes
}

func bindLegacySession(sess *Session, channelGateways []string) FormatChange {
	if terminalChannel(*sess) {
		channelGateways = []string{terminalGateway}
	}
	if len(channelGateways) == 0 {
		sess.Gateways = nil
		sess.Dormant = true
		return FormatChange{Kind: ChangeSessionDormant, Session: sess.Name}
	}
	sess.Gateways = slices.Clone(channelGateways)
	return FormatChange{Kind: ChangeGatewaysBound, Session: sess.Name, Value: strings.Join(sess.Gateways, ", ")}
}
