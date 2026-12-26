package shipment

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/internal/localname"
)

func archiveOf(files map[string][]byte) (io.Reader, error) {
	var archive bytes.Buffer
	writer := tar.NewWriter(&archive)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		header := &tar.Header{Name: name, Mode: int64(privateFileMode.Perm()), Size: int64(len(files[name])), Typeflag: tar.TypeReg}
		if err := writeMember(writer, header, files[name]); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return &archive, nil
}

func writeMember(writer *tar.Writer, header *tar.Header, content []byte) error {
	if err := writer.WriteHeader(header); err != nil {
		return err
	}
	_, err := writer.Write(content)
	return err
}

type stagedArchive struct {
	settings map[string][]byte
	files    []byte
}

func readArchive(src io.Reader, worktree string) (stagedArchive, error) {
	staged := stagedArchive{settings: make(map[string][]byte)}
	var rest bytes.Buffer
	writer := tar.NewWriter(&rest)
	err := eachFile(src, worktree, func(reader *tar.Reader, header *tar.Header) error {
		return staged.add(writer, reader, header)
	})
	if err != nil {
		return stagedArchive{}, err
	}
	if err := writer.Close(); err != nil {
		return stagedArchive{}, &UnpackError{Worktree: worktree, Cause: err}
	}
	staged.files = rest.Bytes()
	return staged, nil
}

func (s *stagedArchive) add(writer *tar.Writer, reader *tar.Reader, header *tar.Header) error {
	content, err := contentOf(reader, header)
	if err != nil {
		return err
	}
	if agent.IsSharedSettings(header.Name) {
		s.settings[header.Name] = content
		return nil
	}
	return writeMember(writer, header, content)
}

func extract(src io.Reader, worktree string) error {
	if err := os.MkdirAll(worktree, privateDirMode); err != nil {
		return &UnpackError{Worktree: worktree, Cause: err}
	}
	root, err := os.OpenRoot(worktree)
	if err != nil {
		return &UnpackError{Worktree: worktree, Cause: err}
	}
	defer obs.CloseRead(root)
	return eachFile(src, worktree, func(reader *tar.Reader, header *tar.Header) error {
		return extractMember(reader, header, root)
	})
}

func eachFile(src io.Reader, worktree string, take func(reader *tar.Reader, header *tar.Header) error) error {
	reader := tar.NewReader(src)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return &UnpackError{Worktree: worktree, Cause: err}
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		if err := take(reader, header); err != nil {
			return &UnpackError{Worktree: worktree, Member: header.Name, Cause: err}
		}
	}
}

func extractMember(reader *tar.Reader, header *tar.Header, root *os.Root) error {
	name := filepath.FromSlash(header.Name)
	if err := localname.Check(name); err != nil {
		return &UnsafeMemberError{Member: header.Name, Root: root.Name(), Cause: err}
	}
	if err := root.MkdirAll(filepath.Dir(name), privateDirMode); err != nil {
		return err
	}
	if err := refuseLink(root, name); err != nil {
		return err
	}
	content, err := contentOf(reader, header)
	if err != nil {
		return err
	}
	return agent.WriteFileAt(root, name, content, header.FileInfo().Mode().Perm())
}

func refuseLink(root *os.Root, name string) error {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return &agent.SymlinkedFileError{Path: filepath.Join(root.Name(), name)}
	}
	return nil
}

func contentOf(reader *tar.Reader, header *tar.Header) ([]byte, error) {
	var content bytes.Buffer
	if _, err := io.CopyN(&content, reader, header.Size); err != nil {
		return nil, err
	}
	return content.Bytes(), nil
}
