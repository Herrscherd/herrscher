package clitext

// Keys of the messages of a daemon that starts, resumes and stops.
const (
	DaemonAttachments    = "cli.daemon.attachments"
	DaemonEventsSocket   = "cli.daemon.events_socket"
	DaemonInstanceLocked = "cli.daemon.instance_locked"
	DaemonRestartResumed = "cli.daemon.restart_resumed"
	ResumePostponed      = "cli.resume.postponed"
	DaemonSocketTaken    = "cli.daemon.socket_taken"
)

func daemonKeys() map[Key][]string {
	return map[Key][]string{
		DaemonAttachments:    nil,
		DaemonEventsSocket:   {ParamVaultPath},
		DaemonInstanceLocked: {ParamVaultPath},
		DaemonRestartResumed: nil,
		ResumePostponed:      {ParamName},
		DaemonSocketTaken:    {ParamVaultPath},
	}
}
