package clitext

// Keys of the daemon lock failures.
const (
	LockHeld         = "cli.lock.held"
	LockHeldBy       = "cli.lock.held_by"
	LockInstanceHeld = "cli.lock.instance_held"
	LockUnsafe       = "cli.lock.unsafe"
)

func lockKeys() map[Key][]string {
	return map[Key][]string{
		LockHeld:         {ParamPath},
		LockHeldBy:       {ParamPath, ParamPID},
		LockInstanceHeld: {ParamPath},
		LockUnsafe:       {ParamPath},
	}
}
