//go:build !unix

package envx

import "io/fs"

func ownedByThisUser(fs.FileInfo) bool {
	return true
}
