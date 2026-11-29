//go:build !linux

package host

func setNotDumpable() error {
	return nil
}
