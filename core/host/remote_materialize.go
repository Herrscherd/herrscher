package host

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func stageAgentTar(messages *hostMessages, sessionAgent agent.Agent, remoteWorktree, remoteBin string) (io.Reader, error) {
	stage, err := os.MkdirTemp("", "herrscher-agent-")
	if err != nil {
		return nil, wrapHost(messages, err, "remote.stage_agent", map[string]any{nameParam: sessionAgent.Name})
	}
	defer func() { logCleanup(os.RemoveAll(stage)) }()
	if err := sessionAgent.MaterializeIntoAs(stage, remoteWorktree, remoteBin); err != nil {
		return nil, wrapHost(messages, err, "remote.stage_agent", map[string]any{nameParam: sessionAgent.Name})
	}
	var buf bytes.Buffer
	if err := tarDir(stage, &buf); err != nil {
		return nil, wrapHost(messages, err, "remote.pack_agent", map[string]any{nameParam: sessionAgent.Name})
	}
	return &buf, nil
}

func stageMCPTar(messages *hostMessages, selection agent.MCPSelection, remoteWorktree string) (io.Reader, error) {
	stage, err := os.MkdirTemp("", "herrscher-mcp-")
	if err != nil {
		return nil, wrapHost(messages, err, "remote.stage_mcp", nil)
	}
	defer func() { logCleanup(os.RemoveAll(stage)) }()
	if err := agent.ProvisionMCPInto(stage, remoteWorktree, selection); err != nil {
		return nil, wrapHost(messages, err, "remote.stage_mcp", nil)
	}
	var buf bytes.Buffer
	if err := tarDir(stage, &buf); err != nil {
		return nil, wrapHost(messages, err, "remote.pack_mcp", nil)
	}
	return &buf, nil
}

func tarDir(root string, writer io.Writer) error {
	stage, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer closeRead(stage)
	tarWriter := tar.NewWriter(writer)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		hdr := &tar.Header{
			Name:     filepath.ToSlash(rel),
			Mode:     int64(info.Mode().Perm()),
			Size:     info.Size(),
			Typeflag: tar.TypeReg,
		}
		if writeErr := tarWriter.WriteHeader(hdr); writeErr != nil {
			return writeErr
		}
		file, err := stage.Open(rel)
		if err != nil {
			return err
		}
		defer closeRead(file)
		_, err = io.Copy(tarWriter, file)
		return err
	})
	if err != nil {
		return err
	}
	return tarWriter.Close()
}

func extractTar(messages *hostMessages, src io.Reader, dst string) error {
	if err := os.MkdirAll(dst, privateDirMode); err != nil {
		return wrapHost(messages, err, "remote.extract_archive", map[string]any{pathParam: dst})
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		return wrapHost(messages, err, "remote.extract_archive", map[string]any{pathParam: dst})
	}
	defer closeRead(root)
	tarReader := tar.NewReader(src)
	for {
		hdr, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return wrapHost(messages, err, "remote.extract_archive", map[string]any{pathParam: dst})
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if err := extractRegularMember(messages, tarReader, hdr, root); err != nil {
			return wrapHost(messages, err, "remote.extract_member", map[string]any{"Member": hdr.Name})
		}
	}
}

func extractRegularMember(messages *hostMessages, reader *tar.Reader, hdr *tar.Header, root *os.Root) error {
	name := filepath.FromSlash(hdr.Name)
	if !filepath.IsLocal(name) {
		return &unsafeTarMemberError{messages: messages, Member: hdr.Name, Root: root.Name()}
	}
	if mkdirErr := root.MkdirAll(filepath.Dir(name), privateDirMode); mkdirErr != nil {
		return mkdirErr
	}
	if err := refuseLinkMember(root, name); err != nil {
		return err
	}
	return writeTarMember(reader, hdr, root, name)
}

func refuseLinkMember(root *os.Root, name string) error {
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

func writeTarMember(reader *tar.Reader, hdr *tar.Header, root *os.Root, name string) error {
	var content bytes.Buffer
	if _, err := io.CopyN(&content, reader, hdr.Size); err != nil {
		return err
	}
	return agent.WriteFileAt(root, name, content.Bytes(), hdr.FileInfo().Mode().Perm())
}
