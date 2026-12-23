// Package conversation reads and forks the transcripts that a backend keeps
// for each conversation, so a session can return to an earlier message and
// continue from there under a new conversation id. A backend that declares no
// conversation format is reported as unsupported.
package conversation

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
	"github.com/Herrscherd/herrscher/internal/localname"
)

const (
	// Start is the position of a conversation before its first message.
	Start = "start"

	dirMode              = 0o750
	fileMode             = 0o600
	scannerInitialBuffer = 1 << 20
	scannerMaxLine       = 64 << 20
	tailWindow           = 64 << 10
	uuidBytes            = 16
	uuidVersionIndex     = 6
	uuidVariantIndex     = 8
	uuidVersionBits      = 0x0f
	uuidVersion4         = 0x40
	uuidVariantBits      = 0x3f
	uuidVariant10        = 0x80
)

var (
	// ErrUnsupported is returned when a backend keeps no transcript this package can read.
	ErrUnsupported = errors.New("conversation restore is not supported by this backend")
	// ErrMessageNotFound is returned when a transcript has no message with the asked id.
	ErrMessageNotFound = errors.New("message is not in the transcript")
	// ErrInvalidToken is returned for a conversation token that is not a single file name.
	ErrInvalidToken = localized.NewSentinel(clitext.HostFaultConversationIDRefused, "conversation token must be a single file name")
	// ErrTokenTaken is returned when a conversation is carried under a token that already names a transcript.
	ErrTokenTaken = errors.New("conversation token is already in use")
)

// Store is where the backend of the kind Backend keeps the conversations of the user whose home directory is Home.
type Store struct {
	Backend     string
	Home        string
	Profile     string
	writeStream writeFunc
}

type writeFunc func(path string, src io.Reader, perm os.FileMode) error

type transcripts struct {
	format contracts.ConversationFormat
	dir    string
	write  writeFunc
}

func (s Store) transcripts() (transcripts, error) {
	decl, ok := declaration.Of(s.Backend)
	if !ok || decl.Conversations == nil || decl.Transcripts == nil {
		return transcripts{}, ErrUnsupported
	}
	root := s.Profile
	if root == "" {
		root = filepath.Join(s.Home, decl.Home.Dir)
	}
	dir, kept := decl.Transcripts.Dir(root)
	if !kept {
		return transcripts{}, ErrUnsupported
	}
	return transcripts{format: decl.Conversations, dir: dir, write: s.writer()}, nil
}

func (s Store) writer() writeFunc {
	if s.writeStream != nil {
		return s.writeStream
	}
	return atomicfile.WriteStream
}

func (t transcripts) file(dir, token string) (string, error) {
	if err := CheckToken(token); err != nil {
		return "", err
	}
	name := t.format.File(dir, token)
	if err := localname.Check(name); err != nil {
		return "", fmt.Errorf("%w: its file is outside the transcripts of the backend: %w", ErrUnsupported, err)
	}
	return name, nil
}

// Position returns the id of the last message of the transcript that token
// names in dir, or [Start] when there is no token or no message yet.
func (s Store) Position(dir, token string) (string, error) {
	if token == "" {
		return Start, nil
	}
	kept, err := s.transcripts()
	if err != nil {
		return "", err
	}
	last, err := kept.lastMessageID(dir, token)
	if err != nil {
		return "", err
	}
	if last == "" {
		return Start, nil
	}
	return last, nil
}

func (t transcripts) lastMessageID(dir, token string) (string, error) {
	name, err := t.file(dir, token)
	if err != nil {
		return "", err
	}
	file, err := t.open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w: no transcript for %s", ErrUnsupported, token)
	}
	if err != nil {
		return "", err
	}
	last, err := t.tailMessageID(file)
	return last, errors.Join(err, file.Close())
}

func (t transcripts) tailMessageID(file *os.File) (string, error) {
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	for window := int64(tailWindow); ; window *= 2 {
		start := max(info.Size()-window, 0)
		messageID, err := t.messageIDFrom(file, start, info.Size())
		if err != nil || messageID != "" || start == 0 {
			return messageID, err
		}
	}
}

func (t transcripts) messageIDFrom(file *os.File, start, size int64) (string, error) {
	raw := make([]byte, size-start)
	if _, err := file.ReadAt(raw, start); err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	lines := bytes.Split(raw, []byte{'\n'})
	if start > 0 {
		lines = lines[1:]
	}
	for index := len(lines) - 1; index >= 0; index-- {
		if id := t.format.MessageID(bytes.TrimSpace(lines[index])); id != "" {
			return id, nil
		}
	}
	return "", nil
}

// Fork copies the transcript of token in srcDir up to and including message
// position, gives it the id newToken, and stores it for dstDir. It returns
// newToken, or an empty token when position is [Start], which has no
// transcript to copy. It returns an error wrapping [ErrMessageNotFound] when
// position is not in the transcript.
func (s Store) Fork(srcDir, token, position, dstDir, newToken string) (string, error) {
	return s.Carry(srcDir, token, position, s, dstDir, newToken)
}

// CarryCurrent copies the conversation of token up to its position under newToken, or copies nothing when it is empty.
func CarryCurrent(from, destination Store, dir, token, newToken string) (string, error) {
	position, err := from.Position(dir, token)
	if err != nil {
		return "", err
	}
	if position == Start {
		return "", nil
	}
	return from.Carry(dir, token, position, destination, dir, newToken)
}

// Carry copies the transcript of token up to message position into the store dst under newToken, or returns an empty token for [Start].
func (s Store) Carry(srcDir, token, position string, dst Store, dstDir, newToken string) (string, error) {
	if position == Start {
		return "", nil
	}
	kept, err := s.transcripts()
	if err != nil {
		return "", err
	}
	source, err := kept.file(srcDir, token)
	if err != nil {
		return "", err
	}
	if tokenErr := CheckToken(newToken); tokenErr != nil {
		return "", tokenErr
	}
	target, err := dst.TranscriptPath(dstDir, newToken)
	if err != nil {
		return "", err
	}
	if _, statErr := os.Stat(target); statErr == nil {
		return "", fmt.Errorf("%w: %s", ErrTokenTaken, newToken)
	}
	cut, err := kept.cutLine(source, token, position)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(target), dirMode); err != nil {
		return "", err
	}
	if err := kept.writeRenamedPrefix(source, token, cut, newToken, target); err != nil {
		return "", errors.Join(err, dst.Discard(dstDir, newToken))
	}
	return newToken, nil
}

func (t transcripts) writeRenamedPrefix(source, token string, cut int, newToken, target string) error {
	file, err := t.openTranscript(source, token)
	if err != nil {
		return err
	}
	return errors.Join(t.streamRenamedPrefix(file, cut, newToken, target), file.Close())
}

func (t transcripts) streamRenamedPrefix(file io.Reader, cut int, newToken, target string) error {
	reader, writer := io.Pipe()
	renamed := make(chan error, 1)
	go func() {
		renameErr := t.renamedPrefix(writer, file, cut, newToken)
		renamed <- errors.Join(renameErr, writer.CloseWithError(renameErr))
	}()
	writeErr := t.write(target, reader, fileMode)
	return errors.Join(writeErr, reader.CloseWithError(writeErr), <-renamed)
}

func (t transcripts) renamedPrefix(out io.Writer, src io.Reader, cut int, newToken string) error {
	return eachLine(src, func(index int, line []byte) (bool, error) {
		if index > cut {
			return false, nil
		}
		renamed, err := t.format.Rename(line, newToken)
		if err != nil {
			return false, err
		}
		if _, err := out.Write(append(renamed, '\n')); err != nil {
			return false, err
		}
		return true, nil
	})
}

// Discard removes the transcript of token stored for dir, and a transcript already gone is not an error.
func (s Store) Discard(dir, token string) error {
	target, err := s.TranscriptPath(dir, token)
	if err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// NewToken returns a random version 4 UUID, the id a forked conversation takes.
func NewToken() (string, error) {
	var randomBytes [uuidBytes]byte
	if _, err := rand.Read(randomBytes[:]); err != nil {
		return "", err
	}
	randomBytes[uuidVersionIndex] = randomBytes[uuidVersionIndex]&uuidVersionBits | uuidVersion4
	randomBytes[uuidVariantIndex] = randomBytes[uuidVariantIndex]&uuidVariantBits | uuidVariant10
	return fmt.Sprintf("%x-%x-%x-%x-%x", randomBytes[0:4], randomBytes[4:6], randomBytes[6:8], randomBytes[8:10], randomBytes[10:16]), nil
}

// TranscriptPath returns where the backend keeps the transcript of token for
// the working directory dir. It returns [ErrInvalidToken] when token is not a
// single file name, and [ErrUnsupported] when the backend keeps no transcript
// or names a file outside their directory.
func (s Store) TranscriptPath(dir, token string) (string, error) {
	kept, err := s.transcripts()
	if err != nil {
		return "", err
	}
	name, err := kept.file(dir, token)
	if err != nil {
		return "", err
	}
	return filepath.Join(kept.dir, name), nil
}

// CheckToken returns an error wrapping [ErrInvalidToken] when token is not a single file name.
func CheckToken(token string) error {
	if token == "" || token == "." || token == ".." || strings.ContainsAny(token, "/\\\x00") {
		return fmt.Errorf("%w: %q", ErrInvalidToken, token)
	}
	return nil
}

func (t transcripts) cutLine(name, token, position string) (int, error) {
	file, err := t.openTranscript(name, token)
	if err != nil {
		return 0, err
	}
	cut, err := t.positionLine(file, token, position)
	return cut, errors.Join(err, file.Close())
}

func (t transcripts) positionLine(file io.Reader, token, position string) (int, error) {
	cut := -1
	err := eachLine(file, func(index int, line []byte) (bool, error) {
		if t.format.MessageID(line) != position {
			return true, nil
		}
		cut = index
		return false, nil
	})
	if err != nil {
		return 0, err
	}
	if cut < 0 {
		return 0, fmt.Errorf("%w: %s in %s", ErrMessageNotFound, position, token)
	}
	return cut, nil
}

func (t transcripts) openTranscript(name, token string) (*os.File, error) {
	file, err := t.open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: no transcript for %s", ErrUnsupported, token)
	}
	return file, err
}

func (t transcripts) open(name string) (*os.File, error) {
	root, err := os.OpenRoot(t.dir)
	if err != nil {
		return nil, err
	}
	file, openErr := root.Open(name)
	return file, errors.Join(openErr, root.Close())
}

func eachLine(src io.Reader, visit func(index int, line []byte) (bool, error)) error {
	scanner := bufio.NewScanner(src)
	scanner.Buffer(make([]byte, 0, scannerInitialBuffer), scannerMaxLine)
	index := 0
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		more, err := visit(index, line)
		if err != nil || !more {
			return err
		}
		index++
	}
	return scanner.Err()
}
