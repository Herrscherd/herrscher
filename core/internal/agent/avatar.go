package agent

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	avatarsDir        = ".avatars"
	avatarFrameFile   = "avatar-frame.json"
	avatarHistoryFile = "avatar-history.json"
	bankValueParts    = 3
	picturePNG        = "png"
	pictureJPEG       = "jpeg"
	pictureGIF        = "gif"
)

// MaxAvatarVersions is how many pictures an agent keeps in its history, the oldest going first but never the one in use.
const MaxAvatarVersions = 20

// MaxAvatarBytes is the size of the largest picture an agent may store.
const MaxAvatarBytes = 2 << 20

// MaxAvatarSide is the largest side in pixels of a picture an agent may store.
const MaxAvatarSide = 4096

const (
	AvatarRefusedFormat  = "format"
	AvatarRefusedBytes   = "bytes"
	AvatarRefusedSide    = "side"
	AvatarRefusedValue   = "value"
	AvatarRefusedMissing = "missing"
)

// AvatarRefusedError reports a picture the store refuses, by the reason it is refused: its format, its size, its side, a value that is not a stored picture, or a stored picture that is missing.
type AvatarRefusedError struct {
	Reason string
}

func (e *AvatarRefusedError) Error() string {
	return "picture refused: " + e.Reason
}

// AvatarVersion is one picture an agent has stored, and when it was stored.
type AvatarVersion struct {
	Value     string    `json:"value"`
	CreatedAt time.Time `json:"createdAt"`
}

// AvatarFrame is the framing of an agent picture: its zoom in percent, its quarter turns in degrees, and the offset of the picture in percent of its side.
type AvatarFrame struct {
	Zoom int     `json:"zoom"`
	Turn int     `json:"turn"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

const (
	minFrameZoom = 100
	maxFrameZoom = 150
	quarterTurn  = 90
	fullTurn     = 360
)

// Validate reports the first field of the framing outside its bounds, the zoom between 100 and 150, the turn a quarter turn, and each offset within what the zoom leaves visible.
func (f AvatarFrame) Validate() error {
	if f.Zoom < minFrameZoom || f.Zoom > maxFrameZoom {
		return &ProfileValueError{Field: "zoom", Value: fmt.Sprint(f.Zoom)}
	}
	if f.Turn < 0 || f.Turn >= fullTurn || f.Turn%quarterTurn != 0 {
		return &ProfileValueError{Field: "turn", Value: fmt.Sprint(f.Turn)}
	}
	limit := frameReach(f.Zoom)
	if !withinReach(f.X, limit) {
		return &ProfileValueError{Field: "x", Value: fmt.Sprint(f.X)}
	}
	if !withinReach(f.Y, limit) {
		return &ProfileValueError{Field: "y", Value: fmt.Sprint(f.Y)}
	}
	return nil
}

func frameReach(zoom int) float64 {
	return (100 - 10_000/float64(zoom)) / 2
}

func withinReach(offset, limit float64) bool {
	return offset >= -limit && offset <= limit
}

// AvatarFormat names the format of a picture from its bytes, png, jpeg or gif, and refuses any other.
func AvatarFormat(content []byte) (string, error) {
	_, format, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil || extensionOf(format) == "" {
		return "", &AvatarRefusedError{Reason: AvatarRefusedFormat}
	}
	return format, nil
}

func extensionOf(format string) string {
	switch format {
	case picturePNG:
		return "png"
	case pictureJPEG:
		return "jpg"
	case pictureGIF:
		return "gif"
	}
	return ""
}

func checkPicture(content []byte) (string, error) {
	if len(content) > MaxAvatarBytes {
		return "", &AvatarRefusedError{Reason: AvatarRefusedBytes}
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil || extensionOf(format) == "" {
		return "", &AvatarRefusedError{Reason: AvatarRefusedFormat}
	}
	if config.Width > MaxAvatarSide || config.Height > MaxAvatarSide {
		return "", &AvatarRefusedError{Reason: AvatarRefusedSide}
	}
	return format, nil
}

// BankValue splits an avatar that names a picture of a bank, written family:bank:hash.
func BankValue(value string) (family, bank, hash string, found bool) {
	parts := strings.Split(value, ":")
	if len(parts) != bankValueParts || slices.ContainsFunc(parts, func(part string) bool { return part == "" }) {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

func isPictureValue(value string) bool {
	if _, _, _, found := BankValue(value); found {
		return true
	}
	return hasPictureExtension(value)
}

func hasPictureExtension(value string) bool {
	return strings.HasSuffix(value, ".png") || strings.HasSuffix(value, ".jpg") || strings.HasSuffix(value, ".gif")
}

func isStoredValue(value string) bool {
	return hasPictureExtension(value) && !strings.ContainsAny(value, `/\:`) && !strings.Contains(value, "..") && !strings.ContainsFunc(value, unicode.IsSpace)
}

func avatarsRoot(root string) string {
	return filepath.Join(root, avatarsDir)
}

// StoreAvatar keeps a picture under the pictures shared by every agent, names it after its content, and records it in the history of the agent. The same content gives the same value.
func (s *Store) StoreAvatar(name string, content []byte) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	home, err := s.home(name)
	if err != nil {
		return "", err
	}
	format, err := checkPicture(content)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(content)
	value := hex.EncodeToString(sum[:]) + "." + extensionOf(format)
	if err := withHome(avatarsRoot(s.root), func(pictures homeFS) error { return pictures.write(value, content, fileMode) }); err != nil {
		return "", err
	}
	dropped, err := recordAvatar(home, value, time.Now())
	if err != nil {
		return "", err
	}
	return value, s.releaseAvatars(dropped)
}

// ReadAvatar returns the bytes of a picture stored by StoreAvatar.
func (s *Store) ReadAvatar(value string) ([]byte, error) {
	if !isStoredValue(value) {
		return nil, &AvatarRefusedError{Reason: AvatarRefusedValue}
	}
	var content []byte
	err := withHome(avatarsRoot(s.root), func(pictures homeFS) error {
		read, readErr := pictures.read(value)
		content = read
		return readErr
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, &AvatarRefusedError{Reason: AvatarRefusedMissing}
	}
	return content, err
}

// AvatarVersions returns the pictures an agent has stored, the most recent first.
func (s *Store) AvatarVersions(name string) ([]AvatarVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	home, err := s.home(name)
	if err != nil {
		return nil, err
	}
	return readAvatarHistory(home)
}

// SetAvatarFrame keeps the framing of the picture of an agent, which must be a picture.
func (s *Store) SetAvatarFrame(name string, frame AvatarFrame) error {
	if err := frame.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	home, err := s.home(name)
	if err != nil {
		return err
	}
	current := readTrimmed(home, avatarFile)
	if !isPictureValue(current) {
		return &ProfileValueError{Field: avatarFile, Value: current}
	}
	buf, err := json.Marshal(frame)
	if err != nil {
		return fmt.Errorf("encode %s: %w", avatarFrameFile, err)
	}
	return atomicfile.Write(filepath.Join(home, avatarFrameFile), buf, fileMode)
}

func readAvatarFrame(home string) *AvatarFrame {
	buf, err := os.ReadFile(filepath.Join(home, avatarFrameFile))
	if err != nil {
		return nil
	}
	var frame AvatarFrame
	if err := json.Unmarshal(buf, &frame); err != nil {
		return nil
	}
	return &frame
}

func readAvatarHistory(home string) ([]AvatarVersion, error) {
	buf, err := os.ReadFile(filepath.Clean(filepath.Join(home, avatarHistoryFile)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", avatarHistoryFile, err)
	}
	var versions []AvatarVersion
	if err := json.Unmarshal(buf, &versions); err != nil {
		return nil, fmt.Errorf("decode %s: %w", avatarHistoryFile, err)
	}
	return versions, nil
}

func recordAvatar(home, value string, storedAt time.Time) ([]string, error) {
	versions, err := readAvatarHistory(home)
	if err != nil {
		return nil, err
	}
	kept := slices.DeleteFunc(slices.Clone(versions), func(version AvatarVersion) bool { return version.Value == value })
	updated := append([]AvatarVersion{{Value: value, CreatedAt: storedAt.UTC()}}, kept...)
	current := readTrimmed(home, avatarFile)
	var dropped []string
	for len(updated) > MaxAvatarVersions {
		index := oldestDroppable(updated, current)
		if index < 0 {
			break
		}
		dropped = append(dropped, updated[index].Value)
		updated = slices.Delete(updated, index, index+1)
	}
	buf, err := json.Marshal(updated)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", avatarHistoryFile, err)
	}
	return dropped, atomicfile.Write(filepath.Join(home, avatarHistoryFile), buf, fileMode)
}

func oldestDroppable(versions []AvatarVersion, current string) int {
	for index := len(versions) - 1; index >= 0; index-- {
		if versions[index].Value != current {
			return index
		}
	}
	return -1
}

func (s *Store) releaseAvatars(values []string) error {
	for _, value := range values {
		kept, err := s.avatarKept(value)
		if err != nil {
			return err
		}
		if kept {
			continue
		}
		if err := withHome(avatarsRoot(s.root), func(pictures homeFS) error { return pictures.remove(value) }); err != nil {
			return fmt.Errorf("remove picture %s: %w", value, err)
		}
	}
	return nil
}

func (s *Store) avatarKept(value string) (bool, error) {
	names, err := s.names()
	if err != nil {
		return false, err
	}
	for _, name := range names {
		home := filepath.Join(s.root, name)
		if readTrimmed(home, avatarFile) == value {
			return true, nil
		}
		history, readErr := readAvatarHistory(home)
		if readErr != nil {
			return false, readErr
		}
		if slices.ContainsFunc(history, func(version AvatarVersion) bool { return version.Value == value }) {
			return true, nil
		}
	}
	return false, nil
}
