package clitext

const (
	NoticeListEmpty = "cli.notice.list.empty"
	NoticeListRow   = "cli.notice.list.row"
)

func noticeKeys() map[Key][]string {
	return map[Key][]string{
		NoticeListEmpty: nil,
		NoticeListRow:   {ParamWhen, ParamName, ParamNotice},
	}
}
