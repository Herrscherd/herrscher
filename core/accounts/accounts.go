// Package accounts stores the vendor account profiles of the host and reads each one's login state.
package accounts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	defaultsFileName = "defaults.json"
	labelsFileName   = "labels.json"
	defaultsLockWait = 10 * time.Second
	statusWaitDelay  = time.Second
	dirMode          = 0o700
	fileMode         = 0o600
)

var (
	// ErrExists reports a profile name already taken for its vendor.
	ErrExists = errors.New("account profile already exists")
	// ErrNotFound reports a profile that has no directory.
	ErrNotFound = errors.New("account profile does not exist")
	// ErrInUse reports a profile a live session still references.
	ErrInUse = errors.New("account profile is used by a live session")
)

// Profile is one stored account profile of a vendor.
type Profile struct {
	Vendor  string
	Name    string
	Dir     string
	Default bool
	Label   string
}

// Store keeps the profile directories and the vendor defaults under Root.
type Store struct {
	Root string
}

// DefaultRoot returns the accounts directory under the user home.
func DefaultRoot(home string) string {
	return filepath.Join(home, ".config", "herrscher", "accounts")
}

// Dir returns the directory of one profile, refusing a vendor that has no profile home.
func (s Store) Dir(vendor string, name contracts.ProfileName) (string, error) {
	if err := requireProfileHome(vendor); err != nil {
		return "", err
	}
	return filepath.Join(s.Root, vendor, string(name)), nil
}

// Create makes a private profile directory and refuses an existing one.
func (s Store) Create(vendor string, name contracts.ProfileName) (string, error) {
	dir, err := s.Dir(vendor, name)
	if err != nil {
		return "", err
	}
	if _, statErr := os.Stat(dir); statErr == nil {
		return "", fmt.Errorf("%s/%s: %w", vendor, name, ErrExists)
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return "", fmt.Errorf("stat profile dir: %w", statErr)
	}
	if err = os.MkdirAll(dir, dirMode); err != nil {
		return "", fmt.Errorf("create profile dir: %w", err)
	}
	if err = os.Chmod(dir, dirMode); err != nil {
		return "", fmt.Errorf("restrict profile dir: %w", err)
	}
	return dir, nil
}

// List returns every stored profile, sorted by vendor and name.
func (s Store) List() ([]Profile, error) {
	defaults, err := s.loadDefaults()
	if err != nil {
		return nil, err
	}
	labels, err := s.loadLabels()
	if err != nil {
		return nil, err
	}
	vendors, err := os.ReadDir(s.Root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read accounts root: %w", err)
	}
	var profiles []Profile
	for _, vendor := range vendors {
		if !vendor.IsDir() {
			continue
		}
		vendorProfiles, err := s.listVendor(vendor.Name(), defaults, labels)
		if err != nil {
			return nil, err
		}
		profiles = append(profiles, vendorProfiles...)
	}
	slices.SortFunc(profiles, compareProfiles)
	return profiles, nil
}

func (s Store) listVendor(vendor string, defaults, labels map[string]string) ([]Profile, error) {
	entries, err := os.ReadDir(filepath.Join(s.Root, vendor))
	if err != nil {
		return nil, fmt.Errorf("read %s profiles: %w", vendor, err)
	}
	var profiles []Profile
	for _, entry := range entries {
		name, err := contracts.ParseProfileName(entry.Name())
		if err != nil || !entry.IsDir() {
			continue
		}
		dir, dirErr := s.Dir(vendor, name)
		if dirErr != nil {
			return nil, dirErr
		}
		profiles = append(profiles, Profile{
			Vendor:  vendor,
			Name:    string(name),
			Dir:     dir,
			Default: defaults[vendor] == string(name),
			Label:   labels[labelKey(vendor, string(name))],
		})
	}
	return profiles, nil
}

func compareProfiles(left, right Profile) int {
	if left.Vendor != right.Vendor {
		return strings.Compare(left.Vendor, right.Vendor)
	}
	return strings.Compare(left.Name, right.Name)
}

// SetDefault makes a stored profile the vendor default.
func (s Store) SetDefault(ctx context.Context, vendor string, name contracts.ProfileName) error {
	dir, err := s.Dir(vendor, name)
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(dir); statErr != nil {
		return fmt.Errorf("%s/%s: %w", vendor, name, ErrNotFound)
	}
	return s.updateDefaults(ctx, func(defaults map[string]string) {
		defaults[vendor] = string(name)
	})
}

// Default returns the vendor default profile name, empty when none is set.
func (s Store) Default(vendor string) (string, error) {
	defaults, err := s.loadDefaults()
	if err != nil {
		return "", err
	}
	return defaults[vendor], nil
}

// Remove deletes a profile directory unless a live session uses it.
func (s Store) Remove(ctx context.Context, vendor string, name contracts.ProfileName, inUse bool) error {
	dir, err := s.Dir(vendor, name)
	if err != nil {
		return err
	}
	if inUse {
		return fmt.Errorf("%s/%s: %w", vendor, name, ErrInUse)
	}
	if _, statErr := os.Stat(dir); statErr != nil {
		return fmt.Errorf("%s/%s: %w", vendor, name, ErrNotFound)
	}
	if err = os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove profile dir: %w", err)
	}
	if err := s.updateDefaults(ctx, func(defaults map[string]string) {
		if defaults[vendor] == string(name) {
			delete(defaults, vendor)
		}
	}); err != nil {
		return err
	}
	return s.updateLabels(ctx, func(labels map[string]string) {
		delete(labels, labelKey(vendor, string(name)))
	})
}

// Resolve returns the profile a spawn uses: the session choice, then the vendor default.
func (s Store) Resolve(session, vendor string) (string, string, error) {
	name := session
	if name == "" {
		fallback, err := s.Default(vendor)
		if err != nil {
			return "", "", err
		}
		name = fallback
	}
	if name == "" || name == contracts.NativeProfile {
		return "", "", nil
	}
	profile, err := contracts.ParseProfileName(name)
	if err != nil {
		return "", "", err
	}
	dir, err := s.Dir(vendor, profile)
	if err != nil {
		return "", "", err
	}
	if _, statErr := os.Stat(dir); statErr != nil {
		return "", "", fmt.Errorf("%s/%s: %w", vendor, name, ErrNotFound)
	}
	return name, dir, nil
}

func (s Store) loadDefaults() (map[string]string, error) {
	return readStringMap(s.defaultsPath())
}

func (s Store) loadLabels() (map[string]string, error) {
	return readStringMap(s.labelsPath())
}

func (s Store) defaultsPath() string {
	return filepath.Join(s.Root, defaultsFileName)
}

func (s Store) labelsPath() string {
	return filepath.Join(s.Root, labelsFileName)
}

func labelKey(vendor, name string) string {
	return vendor + "/" + name
}

func readStringMap(path string) (map[string]string, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return make(map[string]string), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read account file: %w", err)
	}
	return parseStringMap(raw)
}

func parseStringMap(raw []byte) (map[string]string, error) {
	values := make(map[string]string)
	if len(raw) == 0 {
		return values, nil
	}
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, fmt.Errorf("parse account file: %w", err)
	}
	return values, nil
}

func (s Store) updateDefaults(ctx context.Context, change func(defaults map[string]string)) error {
	return s.updateStringMap(ctx, s.defaultsPath(), change)
}

func (s Store) updateLabels(ctx context.Context, change func(labels map[string]string)) error {
	return s.updateStringMap(ctx, s.labelsPath(), change)
}

func (s Store) updateStringMap(ctx context.Context, path string, change func(values map[string]string)) error {
	if err := os.MkdirAll(s.Root, dirMode); err != nil {
		return fmt.Errorf("create accounts root: %w", err)
	}
	lockCtx, cancel := context.WithTimeout(ctx, defaultsLockWait)
	defer cancel()
	err := atomicfile.Update(lockCtx, path, fileMode, func(current []byte) ([]byte, error) {
		values, err := parseStringMap(current)
		if err != nil {
			return nil, err
		}
		before := maps.Clone(values)
		change(values)
		if maps.Equal(before, values) {
			return current, nil
		}
		return json.MarshalIndent(values, "", "  ")
	})
	if err != nil {
		return fmt.Errorf("update account file: %w", err)
	}
	return nil
}

// ErrNoStatusCheck is returned for a backend whose declaration names no command that reports its login.
var ErrNoStatusCheck = errors.New("backend declares no status check")

// Runner runs the status check of a vendor CLI under the extra environment and returns its standard output.
type Runner func(ctx context.Context, vendor string, env map[string]string) ([]byte, error)

// OSRunner runs the status check of a vendor CLI on the real system with the extra environment merged in.
func OSRunner(ctx context.Context, vendor string, env map[string]string) ([]byte, error) {
	cmd, err := statusCommand(ctx, vendor)
	if err != nil {
		return nil, err
	}
	cmd.Env = statusEnv(vendor, env)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = statusWaitDelay
	if err = cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			return nil, fmt.Errorf("run %s status: %w", vendor, err)
		}
	}
	return answerOf(stdout.Bytes(), stderr.Bytes()), nil
}

func statusEnv(vendor string, extra map[string]string) []string {
	return backend.MergeEnv(inheritedEnv(vendor, gitenv.Environ()), extra)
}

func inheritedEnv(vendorKind string, environ []string) []string {
	drop := StatusEnvDrop(vendorKind)
	if len(drop) == 0 {
		return environ
	}
	return slices.DeleteFunc(slices.Clone(environ), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(drop, name)
	})
}

// StatusEnvDrop names the variables a backend's status command must not inherit, because while one of them is set the CLI reports it instead of its login.
func StatusEnvDrop(vendorKind string) []string {
	decl, ok := declaration.Of(vendorKind)
	if !ok {
		return nil
	}
	return decl.StatusEnvDrop
}

func answerOf(stdout, stderr []byte) []byte {
	if len(bytes.TrimSpace(stdout)) > 0 {
		return stdout
	}
	return stderr
}

// LoginCommand returns the login command of a backend CLI, not started yet.
func LoginCommand(ctx context.Context, vendorKind string) (*exec.Cmd, error) {
	decl, ok := declaration.Of(vendorKind)
	if !ok || len(decl.Login.Command) == 0 {
		return nil, fmt.Errorf("backend %q: %w", vendorKind, backend.ErrNoProfileHome)
	}
	return commandOf(ctx, decl.Login.Command), nil
}

// AddCommand returns the command line that adds the account name of vendor.
func AddCommand(vendor string, name contracts.ProfileName) string {
	return "herrscher account add " + vendor + " " + string(name)
}

// LoginStatus is what the vendor CLI says of its login: whether it is connected, and the account it is connected as when it names one.
type LoginStatus struct {
	Connected bool
	Login     string
}

// Status reports whether the vendor CLI is logged in under env, and as which account when it names one.
func Status(ctx context.Context, run Runner, vendor string, env map[string]string) (LoginStatus, error) {
	if err := requireProfileHome(vendor); err != nil {
		return LoginStatus{}, err
	}
	out, err := run(ctx, vendor, env)
	if err != nil {
		return LoginStatus{}, fmt.Errorf("%s status: %w", vendor, err)
	}
	return parseLoginStatus(vendor, out)
}

func statusCommand(ctx context.Context, vendorKind string) (*exec.Cmd, error) {
	decl, ok := declaration.Of(vendorKind)
	if !ok {
		return nil, fmt.Errorf("backend %q: %w", vendorKind, backend.ErrNoProfileHome)
	}
	if len(decl.Status) == 0 {
		return nil, fmt.Errorf("backend %q: %w", vendorKind, ErrNoStatusCheck)
	}
	return commandOf(ctx, decl.Status), nil
}

func commandOf(ctx context.Context, argv []string) *exec.Cmd {
	return exec.CommandContext(ctx, argv[0], argv[1:]...)
}

func parseLoginStatus(vendorKind string, out []byte) (LoginStatus, error) {
	signedIn := backend.SignedInFromText
	var identity backend.LoginIdentityReader
	if decl, ok := declaration.Of(vendorKind); ok && decl.LoginStatus != nil {
		signedIn = decl.LoginStatus.SignedIn
		if reader, reads := decl.LoginStatus.(backend.LoginIdentityReader); reads {
			identity = reader
		}
	}
	status, err := readLoginStatus(out, signedIn, identity)
	if err != nil {
		return LoginStatus{}, fmt.Errorf("%s: %w", vendorKind, err)
	}
	return status, nil
}

func readLoginStatus(out []byte, signedIn func([]byte) (bool, error), identity backend.LoginIdentityReader) (LoginStatus, error) {
	loggedIn, err := signedIn(out)
	if err != nil {
		return LoginStatus{}, fmt.Errorf("login status: %w", err)
	}
	if !loggedIn {
		return LoginStatus{}, nil
	}
	status := LoginStatus{Connected: true}
	if identity != nil {
		if login, named := identity.Login(out); named {
			status.Login = login
		}
	}
	return status, nil
}
