//go:build !linux

package host

import "os"

func exchangeEntries(*os.Root, string, string) error {
	return errRevertUnsupportedPlatform
}
