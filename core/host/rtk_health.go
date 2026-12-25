package host

import (
	"context"
	"os"
	"os/exec"

	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/rtk"
)

func measuredRTK() health.RTK {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	status := rtk.Probe(context.Background(), exec.LookPath, home)
	return health.RTK{Present: status.Present, Version: status.Version, UserHook: status.UserHook}
}
