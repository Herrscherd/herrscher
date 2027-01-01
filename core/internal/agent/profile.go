package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	descriptionFile     = "description"
	colorFile           = "color"
	avatarFile          = "avatar"
	languageFile        = "language"
	accountFallbackFile = "account-fallback"
	fallbackModelFile   = "fallback-model"
	fallbackVendorFile  = "fallback-vendor"
	costBudgetFile      = "cost-budget"
	defaultAgentFile    = "default-agent"
	defaultReviewerFile = "default-reviewer"
	duoFile             = "duo"
	visibilityFile      = "visibility"
)

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// ProfileValueError reports a profile value the store refuses to write, naming the field it belongs to and the value as given.
type ProfileValueError struct {
	Field string
	Value string
}

func (e *ProfileValueError) Error() string {
	return fmt.Sprintf("invalid %s %q", e.Field, e.Value)
}

// CheckRename reports why the agent called name cannot take newName, and nothing when it can.
func (s *Store) CheckRename(name, newName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.homeMove(name, newName)
	return err
}

// Rename moves the home of an existing agent to newName, and the defaults that name it. A failure leaves both under the old name.
func (s *Store) Rename(name, newName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	move, err := s.homeMove(name, newName)
	if err != nil {
		return err
	}
	if err = os.Rename(move.from, move.to); err != nil {
		return fmt.Errorf("rename agent %s: %w", name, err)
	}
	if err = s.retargetDefaultsLocked(name, newName); err != nil {
		return errors.Join(err, s.retargetDefaultsLocked(newName, name), os.Rename(move.to, move.from))
	}
	return nil
}

type homeMove struct {
	from string
	to   string
}

func (s *Store) homeMove(name, newName string) (homeMove, error) {
	oldHome, err := s.home(name)
	if err != nil {
		return homeMove{}, err
	}
	if !validateName(newName) {
		return homeMove{}, &InvalidNameError{Name: newName}
	}
	newHome := filepath.Join(s.root, newName)
	_, statErr := os.Lstat(newHome)
	if statErr == nil {
		return homeMove{}, &ExistsError{Name: newName}
	}
	if !errors.Is(statErr, fs.ErrNotExist) {
		return homeMove{}, fmt.Errorf("inspect agent %s: %w", newName, statErr)
	}
	return homeMove{from: oldHome, to: newHome}, nil
}

// Delete removes the home of an existing agent with everything in it.
func (s *Store) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	home, err := s.home(name)
	if err != nil {
		return err
	}
	released, err := storedAvatars(home)
	if err != nil {
		return err
	}
	if err = os.RemoveAll(home); err != nil {
		return fmt.Errorf("delete agent %s: %w", name, err)
	}
	return errors.Join(s.retargetDefaultsLocked(name, ""), s.releaseAvatars(released))
}

// SetDescription writes the one-line description of an existing agent.
func (s *Store) SetDescription(name, text string) error {
	trimmed := strings.TrimSpace(text)
	if strings.ContainsAny(trimmed, "\r\n") {
		return &ProfileValueError{Field: descriptionFile, Value: text}
	}
	return s.setProfileFile(name, descriptionFile, trimmed)
}

// SetColor writes the color of an existing agent as #rrggbb.
func (s *Store) SetColor(name, color string) error {
	trimmed := strings.TrimSpace(color)
	if trimmed != "" && !colorPattern.MatchString(trimmed) {
		return &ProfileValueError{Field: colorFile, Value: color}
	}
	return s.setProfileFile(name, colorFile, trimmed)
}

// SetAvatar writes the avatar of an existing agent, one word such as an emoji or an identifier.
func (s *Store) SetAvatar(name, avatar string) error {
	trimmed := strings.TrimSpace(avatar)
	if strings.ContainsFunc(trimmed, unicode.IsSpace) {
		return &ProfileValueError{Field: avatarFile, Value: avatar}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	home, err := s.home(name)
	if err != nil {
		return err
	}
	if readTrimmed(home, avatarFile) != trimmed {
		if err := os.Remove(filepath.Join(home, avatarFrameFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("clear %s: %w", avatarFrameFile, err)
		}
	}
	return writeProfileFile(home, avatarFile, trimmed)
}

// SetLanguage writes the language of an existing agent, a language the catalog knows.
func (s *Store) SetLanguage(name, lang string) error {
	trimmed := strings.TrimSpace(lang)
	if trimmed != "" {
		if _, err := i18n.ParseLanguage(trimmed); err != nil {
			return &ProfileValueError{Field: languageFile, Value: lang}
		}
	}
	return s.setProfileFile(name, languageFile, trimmed)
}

// SetTags replaces the tags of an existing agent.
func (s *Store) SetTags(name string, tags []string) error {
	for _, tag := range tags {
		if tag == "" || strings.ContainsFunc(tag, isTagSeparator) {
			return &ProfileValueError{Field: tagsFile, Value: tag}
		}
	}
	return s.setProfileFile(name, tagsFile, strings.Join(tags, " "))
}

func isTagSeparator(char rune) bool {
	return char == ',' || unicode.IsSpace(char)
}

// SetModel writes the model of an existing agent.
func (s *Store) SetModel(name, model string) error {
	trimmed := strings.TrimSpace(model)
	if trimmed != "" && !validModelName(trimmed) {
		return &ProfileValueError{Field: modelFile, Value: model}
	}
	return s.setProfileFile(name, modelFile, trimmed)
}

// SetHost writes the default host of an existing agent.
func (s *Store) SetHost(name, host string) error {
	return s.setWordFile(name, hostFile, host)
}

// SetAccount writes the default account of an existing agent.
func (s *Store) SetAccount(name, account string) error {
	return s.setWordFile(name, accountFile, account)
}

func (s *Store) setWordFile(name, file, value string) error {
	trimmed := strings.TrimSpace(value)
	if strings.ContainsFunc(trimmed, unicode.IsSpace) {
		return &ProfileValueError{Field: file, Value: value}
	}
	return s.setProfileFile(name, file, trimmed)
}

// SetVisibility writes who may make an existing agent work. Everyone is the default and leaves no file behind.
func (s *Store) SetVisibility(name string, visibility Visibility) error {
	text := ""
	if visibility != VisibilityEveryone() {
		text = visibility.String()
	}
	return s.setProfileFile(name, visibilityFile, text)
}

// SetAccountFallback writes the account fallback switch of an existing agent.
func (s *Store) SetAccountFallback(name string, value Switch) error {
	switch value {
	case SwitchInherit:
		return s.setProfileFile(name, accountFallbackFile, "")
	case SwitchOn:
		return s.setProfileFile(name, accountFallbackFile, "on")
	case SwitchOff:
		return s.setProfileFile(name, accountFallbackFile, "off")
	case SwitchUnknown:
	}
	return &ProfileValueError{Field: accountFallbackFile, Value: "invalid"}
}

// SetFallbackModel writes the model a session falls back to, and the vendor that serves it, of an existing agent.
func (s *Store) SetFallbackModel(name, vendor, model string) error {
	trimmed := strings.TrimSpace(model)
	if trimmed != "" && !validModelName(trimmed) {
		return &ProfileValueError{Field: fallbackModelFile, Value: model}
	}
	if err := s.setProfileFile(name, fallbackVendorFile, vendorOfFallback(trimmed, vendor)); err != nil {
		return err
	}
	return s.setProfileFile(name, fallbackModelFile, trimmed)
}

func vendorOfFallback(model, vendor string) string {
	if model == "" {
		return ""
	}
	return strings.TrimSpace(vendor)
}

// SetSessionCostBudget writes the default cost cap in dollars of the sessions of an existing agent.
func (s *Store) SetSessionCostBudget(name string, dollars float64) error {
	if dollars < 0 || math.IsInf(dollars, 0) || math.IsNaN(dollars) {
		return &ProfileValueError{Field: costBudgetFile, Value: strconv.FormatFloat(dollars, 'f', -1, 64)}
	}
	text := ""
	if dollars > 0 {
		text = strconv.FormatFloat(dollars, 'f', -1, 64)
	}
	return s.setProfileFile(name, costBudgetFile, text)
}

// SetMemoryBudget writes the memory recall budget of an existing agent.
func (s *Store) SetMemoryBudget(name string, budget MemoryBudget) error {
	if budget.RecallTokens < 0 {
		return &ProfileValueError{Field: "recallTokens", Value: strconv.Itoa(budget.RecallTokens)}
	}
	return s.setJSONFile(name, memoryBudgetFile, budget)
}

// SetSkillsBudget writes the skills budget of an existing agent.
func (s *Store) SetSkillsBudget(name string, budget SkillsBudget) error {
	if budget.MenuTokens < 0 {
		return &ProfileValueError{Field: "menuTokens", Value: strconv.Itoa(budget.MenuTokens)}
	}
	if budget.ExpansionTokens < 0 {
		return &ProfileValueError{Field: "expansionTokens", Value: strconv.Itoa(budget.ExpansionTokens)}
	}
	return s.setJSONFile(name, skillsBudgetFile, budget)
}

// Default returns the name of the default agent, or the empty string when none is set.
func (s *Store) Default() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readDefaultLocked(defaultAgentFile)
}

// SetDefault makes an existing agent the default.
func (s *Store) SetDefault(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.setDefaultLocked(defaultAgentFile, name)
}

// DefaultReviewer returns the name of the agent that reviews pull requests by default, or the empty string when none is set.
func (s *Store) DefaultReviewer() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readDefaultLocked(defaultReviewerFile)
}

// SetDefaultReviewer makes an existing agent the default reviewer, replacing the previous one. An empty name leaves no default reviewer.
func (s *Store) SetDefaultReviewer(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.setDefaultLocked(defaultReviewerFile, name)
}

func (s *Store) setDefaultLocked(file, name string) error {
	if name != "" {
		if _, err := s.home(name); err != nil {
			return err
		}
	}
	return s.writeDefaultLocked(file, name)
}

func (s *Store) retargetDefaultsLocked(name, newName string) error {
	for _, file := range []string{defaultAgentFile, defaultReviewerFile} {
		current, err := s.readDefaultLocked(file)
		if err != nil {
			return err
		}
		if current == name {
			if err := s.writeDefaultLocked(file, newName); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) readDefaultLocked(file string) (string, error) {
	buf, err := os.ReadFile(filepath.Clean(filepath.Join(s.root, file)))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", file, err)
	}
	return strings.TrimSpace(string(buf)), nil
}

func (s *Store) writeDefaultLocked(file, name string) error {
	path := filepath.Join(s.root, file)
	if name == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("clear %s: %w", file, err)
		}
		return nil
	}
	return atomicfile.Write(path, []byte(name), fileMode)
}

func (s *Store) setProfileFile(name, file, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	home, err := s.home(name)
	if err != nil {
		return err
	}
	return writeProfileFile(home, file, value)
}

func writeProfileFile(home, file, value string) error {
	path := filepath.Join(home, file)
	if value == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("clear %s: %w", file, err)
		}
		return nil
	}
	return atomicfile.Write(path, []byte(value), fileMode)
}

func storedAvatars(home string) ([]string, error) {
	history, err := readAvatarHistory(home)
	if err != nil {
		return nil, err
	}
	var stored []string
	if current := readTrimmed(home, avatarFile); isStoredValue(current) {
		stored = append(stored, current)
	}
	for _, version := range history {
		stored = append(stored, version.Value)
	}
	return stored, nil
}

func (s *Store) setJSONFile(name, file string, value any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	home, err := s.home(name)
	if err != nil {
		return err
	}
	buf, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode %s: %w", file, err)
	}
	path := filepath.Join(home, file)
	return atomicfile.Write(path, buf, fileMode)
}
