package clitext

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
