package clitext

// Keys of the queue verbs: their parameters, their refusals and their replies.
const (
	CmdParamQueueID   = "cli.help.param.queue.id"
	CmdParamQueueText = "cli.help.param.queue.text"

	HostFaultQueueNotWaiting     = "cli.host.fault.queue_not_waiting"
	HostFaultQueueClosed         = "cli.host.fault.queue_closed"
	HostFaultQueueCanceled       = "cli.host.fault.queue_canceled"
	HostFaultQueueGuaranteedDrop = "cli.host.fault.queue_guaranteed_drop"
	HostFaultQueueKeptNotSaved   = "cli.host.fault.queue_kept_not_saved"

	QueueListEmpty    = "cli.queue.list.empty"
	QueueListRow      = "cli.queue.list.row"
	QueueStateWaiting = "cli.queue.state.waiting"
	QueueStateKept    = "cli.queue.state.kept"
	QueueDropped      = "cli.queue.dropped"
	QueueEdited       = "cli.queue.edited"
	ParamQueueAuthor  = "Author"
	ParamQueuePreview = "Preview"
	ParamQueueAttach  = "Attachments"
)

func queueKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamQueueID:              nil,
		CmdParamQueueText:            nil,
		HostFaultQueueNotWaiting:     {ParamID},
		HostFaultQueueClosed:         nil,
		HostFaultQueueCanceled:       nil,
		HostFaultQueueGuaranteedDrop: nil,
		HostFaultQueueKeptNotSaved:   nil,
		QueueListEmpty:               {ParamName},
		QueueStateWaiting:            nil,
		QueueStateKept:               nil,
		QueueListRow:                 {ParamID, ParamState, ParamQueueAuthor, ParamOrigin, ParamWhen, ParamQueuePreview, ParamQueueAttach},
		QueueDropped:                 {ParamID, ParamName},
		QueueEdited:                  {ParamID, ParamName},
	}
}
