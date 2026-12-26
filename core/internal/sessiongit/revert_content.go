package sessiongit

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func hashRootEntry(ctx context.Context, repo string, root *os.Root, entry, clean string, beforeOpen func()) (string, error) {
	info, err := root.Lstat(entry)
	if err != nil {
		return "", err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		target, linkErr := root.Readlink(entry)
		if linkErr != nil {
			return "", linkErr
		}
		return hashStdin(ctx, repo, clean, strings.NewReader(target))
	}
	if !info.Mode().IsRegular() {
		return "", ErrRevertStale
	}
	if beforeOpen != nil {
		beforeOpen()
	}
	file, err := checkout.OpenNonBlocking(root, entry)
	if err != nil {
		return "", err
	}
	defer func() { obs.LogCleanup(file.Close()) }()
	opened, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return "", ErrRevertStale
	}
	return hashStdin(ctx, repo, clean, file)
}

func hashStdin(ctx context.Context, repo, clean string, content io.Reader) (string, error) {
	var out bytes.Buffer
	if err := checkout.Pipe(ctx, repo, content, &out, "hash-object", "--stdin", "--path="+clean); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

func streamHeadBlob(ctx context.Context, repo, clean, blob string, out io.Writer) error {
	return checkout.Pipe(ctx, repo, nil, out, "cat-file", "--filters", "--path="+clean, blob)
}

func headLinkTarget(ctx context.Context, repo, blob string) (string, error) {
	var target bytes.Buffer
	err := checkout.Pipe(ctx, repo, nil, &target, "cat-file", "blob", blob)
	return target.String(), err
}
