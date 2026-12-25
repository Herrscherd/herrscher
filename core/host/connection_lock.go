package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/internal/filelock"
)

func lockConnectionIDs(ctx context.Context, statePath string) (func(), error) {
	dir, base := filepath.Split(statePath)
	root, err := os.OpenRoot(filepath.Clean(dir))
	if err != nil {
		return nil, err
	}
	release, err := filelock.AcquireIn(ctx, root, "."+base+".connections.lock")
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return func() {
		release()
		obs.LogCleanup(root.Close())
	}, nil
}
