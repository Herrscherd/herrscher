package clitext

// Keys of the notice command: its listing and the facts of a finished turn.
const (
	NoticeListEmpty        = "cli.notice.list.empty"
	NoticeListRow          = "cli.notice.list.row"
	NoticeListTurn         = "cli.notice.list.turn"
	NoticeTurnFiles        = "cli.notice.turn.files"
	NoticeTurnFilesUnknown = "cli.notice.turn.files_unknown"
	NoticeTurnReady        = "cli.notice.turn.ready"
	NoticeTurnNotReady     = "cli.notice.turn.not_ready"
	ParamNoticeFiles       = "Files"
	ParamNoticeReady       = "Ready"
)

func noticeKeys() map[Key][]string {
	return map[Key][]string{
		NoticeListEmpty:        nil,
		NoticeListRow:          {ParamWhen, ParamName, ParamNotice},
		NoticeListTurn:         {ParamWhen, ParamName, ParamNoticeFiles, ParamDuration, ParamNoticeReady},
		NoticeTurnFiles:        {ParamCount},
		NoticeTurnFilesUnknown: nil,
		NoticeTurnReady:        nil,
		NoticeTurnNotReady:     nil,
	}
}
