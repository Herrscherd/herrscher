package host

const (
	msgDaemonAttachments    messageKey = "daemon.attachments"
	msgDaemonEventsSocket   messageKey = "daemon.events_socket"
	msgDaemonInstanceLocked messageKey = "daemon.instance_locked"
	msgDaemonRestartResumed messageKey = "daemon.restart_resumed"
	msgIssueTaskUndelivered messageKey = "issue.task_undelivered"
	msgResumePostponed      messageKey = "resume.postponed"
	msgDaemonSocketTaken    messageKey = "daemon.socket_taken"
)
