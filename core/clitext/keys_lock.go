package clitext

// Keys of the runtime lock failures.
const (
	LockDir    = "cli.lock.dir"
	LockState  = "cli.lock.state"
	LockUnsafe = "cli.lock.unsafe"
)

func lockKeys() map[Key][]string {
	return map[Key][]string{
		LockDir:    nil,
		LockState:  nil,
		LockUnsafe: {ParamVaultPath},
	}
}
