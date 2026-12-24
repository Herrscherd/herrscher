package host

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/internal/localname"
)

func stageAgentTar(ctx context.Context, messages *clitext.Messages, workspaces agent.Workspaces, sessionAgent agent.Agent, remoteWorktree, remoteBin string) (io.Reader, error) {
	providers, err := workspaces.Stage(ctx, sessionAgent, remoteWorktree, remoteBin)
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.RemoteStageAgent, map[string]any{clitext.ParamName: sessionAgent.Name})
	}
	var buf bytes.Buffer
	tarWriter := tar.NewWriter(&buf)
	if err := writeProviderMembers(tarWriter, providers); err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.RemotePackAgent, map[string]any{clitext.ParamName: sessionAgent.Name})
	}
	if err := tarWriter.Close(); err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.RemotePackAgent, map[string]any{clitext.ParamName: sessionAgent.Name})
	}
	return &buf, nil
}

func writeProviderMembers(tarWriter *tar.Writer, providers map[string][]byte) error {
	for _, name := range slices.Sorted(maps.Keys(providers)) {
		content := providers[name]
		if err := tarWriter.WriteHeader(&tar.Header{Name: name, Mode: int64(ownerOnlyFileMode.Perm()), Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		if _, err := tarWriter.Write(content); err != nil {
			return err
		}
	}
	return nil
}

type stagedArchive struct {
	settings map[string][]byte
	files    []byte
}

func readArchive(messages *clitext.Messages, src io.Reader, dst string) (stagedArchive, error) {
	staged := stagedArchive{settings: make(map[string][]byte)}
	var rest bytes.Buffer
	writer := tar.NewWriter(&rest)
	tarReader := tar.NewReader(src)
	for {
		hdr, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return staged, messages.CausedFailure(i18n.English, err, clitext.RemoteExtractArchive, map[string]any{clitext.ParamVaultPath: dst})
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if err := staged.add(writer, tarReader, hdr); err != nil {
			return staged, messages.CausedFailure(i18n.English, err, clitext.RemoteExtractMember, map[string]any{clitext.ParamMember: hdr.Name})
		}
	}
	if err := writer.Close(); err != nil {
		return staged, messages.CausedFailure(i18n.English, err, clitext.RemoteExtractArchive, map[string]any{clitext.ParamVaultPath: dst})
	}
	staged.files = rest.Bytes()
	return staged, nil
}

func (s *stagedArchive) add(writer *tar.Writer, reader *tar.Reader, hdr *tar.Header) error {
	var content bytes.Buffer
	if _, err := io.CopyN(&content, reader, hdr.Size); err != nil {
		return err
	}
	if agent.IsSharedSettings(hdr.Name) {
		s.settings[hdr.Name] = content.Bytes()
		return nil
	}
	if err := writer.WriteHeader(hdr); err != nil {
		return err
	}
	_, err := writer.Write(content.Bytes())
	return err
}

func extractTar(messages *clitext.Messages, src io.Reader, dst string) error {
	if err := os.MkdirAll(dst, privateDirMode); err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.RemoteExtractArchive, map[string]any{clitext.ParamVaultPath: dst})
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.RemoteExtractArchive, map[string]any{clitext.ParamVaultPath: dst})
	}
	defer obs.CloseRead(root)
	tarReader := tar.NewReader(src)
	for {
		hdr, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return messages.CausedFailure(i18n.English, err, clitext.RemoteExtractArchive, map[string]any{clitext.ParamVaultPath: dst})
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if err := extractRegularMember(messages, tarReader, hdr, root); err != nil {
			return messages.CausedFailure(i18n.English, err, clitext.RemoteExtractMember, map[string]any{clitext.ParamMember: hdr.Name})
		}
	}
}

func extractRegularMember(messages *clitext.Messages, reader *tar.Reader, hdr *tar.Header, root *os.Root) error {
	name := filepath.FromSlash(hdr.Name)
	if err := localname.Check(name); err != nil {
		return &unsafeTarMemberError{messages: messages, Member: hdr.Name, Root: root.Name(), cause: err}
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
