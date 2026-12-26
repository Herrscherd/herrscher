//go:build unix

package envx

import (
	"io/fs"
	"os"
	"syscall"
)

func ownedByThisUser(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid()
}
