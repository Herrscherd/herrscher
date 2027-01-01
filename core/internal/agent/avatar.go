package agent

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
)

// The formats of a picture an agent may store.
const (
	PicturePNG  = "png"
	PictureJPEG = "jpeg"
	PictureGIF  = "gif"
)

// MaxAvatarVersions is how many pictures an agent keeps in its history, the oldest going first but never the one in use.
const MaxAvatarVersions = 20

// MaxAvatarBytes is the size of the largest picture an agent may store.
const MaxAvatarBytes = 2 << 20

// MaxAvatarSide is the largest side in pixels of a picture an agent may store.
const MaxAvatarSide = 4096

// The reasons a picture is refused for.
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
		return &ProfileValueError{Field: "zoom", Value: strconv.Itoa(f.Zoom)}
	}
	if f.Turn < 0 || f.Turn >= fullTurn || f.Turn%quarterTurn != 0 {
		return &ProfileValueError{Field: "turn", Value: strconv.Itoa(f.Turn)}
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
	return circleRadiusPercent - circleRadiusPercent*circleDiameterPercent/float64(zoom)
}

func withinReach(offset, limit float64) bool {
	return offset >= -limit && offset <= limit
}

type pictureFormat struct {
	name      string
	extension string
	config    func(io.Reader) (image.Config, error)
}

func pictureFormats() []pictureFormat {
	return []pictureFormat{
		{name: PicturePNG, extension: "png", config: png.DecodeConfig},
		{name: PictureJPEG, extension: "jpg", config: jpeg.DecodeConfig},
		{name: PictureGIF, extension: "gif", config: gif.DecodeConfig},
	}
}

func extensionOf(name string) string {
	for _, format := range pictureFormats() {
		if format.name == name {
			return format.extension
		}
	}
	return ""
}

// PictureDescription is the format and the size in pixels of a picture an agent may show.
type PictureDescription struct {
	Format string
	Width  int
	Height int
}

// CheckPicture returns the format of a picture an agent may show, and refuses one that is neither PNG, JPEG nor GIF, or over MaxAvatarBytes or MaxAvatarSide.
func CheckPicture(content []byte) (string, error) {
	described, err := DescribePicture(content)
	return described.Format, err
}

// DescribePicture returns the format and the size of a picture an agent may show, and refuses it as [CheckPicture] does.
func DescribePicture(content []byte) (PictureDescription, error) {
	if len(content) > MaxAvatarBytes {
		return PictureDescription{}, &AvatarRefusedError{Reason: AvatarRefusedBytes}
	}
	for _, format := range pictureFormats() {
		config, err := format.config(bytes.NewReader(content))
		if err != nil {
			continue
		}
		if config.Width > MaxAvatarSide || config.Height > MaxAvatarSide {
			return PictureDescription{}, &AvatarRefusedError{Reason: AvatarRefusedSide}
		}
		return PictureDescription{Format: format.name, Width: config.Width, Height: config.Height}, nil
	}
	return PictureDescription{}, &AvatarRefusedError{Reason: AvatarRefusedFormat}
}

// BankPicture names a picture a connector keeps: the family of its commands, its bank, and the hash of the picture.
type BankPicture struct {
	Family string
	Bank   string
	Hash   string
}

// ParseBankPicture reads an avatar written family:bank:hash, and reports whether it is one.
func ParseBankPicture(value string) (BankPicture, bool) {
	parts := strings.Split(value, ":")
	if len(parts) != bankValueParts || slices.ContainsFunc(parts, func(part string) bool { return part == "" }) {
		return BankPicture{}, false
	}
	return BankPicture{Family: parts[0], Bank: parts[1], Hash: parts[2]}, true
}

func isPictureValue(value string) bool {
	if _, found := ParseBankPicture(value); found {
		return true
	}
	return hasPictureExtension(value)
}

func hasPictureExtension(value string) bool {
	return slices.ContainsFunc(pictureFormats(), func(format pictureFormat) bool { return strings.HasSuffix(value, "."+format.extension) })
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
	format, err := CheckPicture(content)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(content)
	value := hex.EncodeToString(sum[:]) + "." + extensionOf(format)
	store := func(pictures homeFS) error { return pictures.write(value, content, fileMode) }
	if storeErr := withHome(avatarsRoot(s.root), store); storeErr != nil {
		return "", storeErr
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
	buf, err := os.ReadFile(filepath.Clean(filepath.Join(home, avatarFrameFile)))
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
		if err = withHome(avatarsRoot(s.root), func(pictures homeFS) error { return pictures.remove(value) }); err != nil {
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
