package clitext

// Separators of the detail that follows a phrase: one cause, then several causes.
const (
	DetailCause  = "cli.detail.cause"
	DetailCauses = "cli.detail.causes"
)

func detailKeys() map[Key][]string {
	return map[Key][]string{
		DetailCause:  nil,
		DetailCauses: nil,
	}
}
