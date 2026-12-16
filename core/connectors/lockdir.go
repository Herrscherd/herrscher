package connectors

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"github.com/Herrscherd/herrscher/internal/filelock"
)

func lockDirIn(ctx context.Context, dir, name string) (*os.Root, func(), error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	release, err := filelock.AcquireIn(ctx, root, name)
	if err != nil {
		return nil, nil, errors.Join(err, root.Close())
	}
	return root, func() {
		release()
		if closeErr := root.Close(); closeErr != nil {
			slog.Warn("close connector directory", "err", closeErr)
		}
	}, nil
}
