package clitext

// Keys of the merge refusals.
const (
	MergeRefused = "cli.merge.refused"
	MergeWrap    = "cli.merge.wrap"
)

func mergeKeys() map[Key][]string {
	return map[Key][]string{
		MergeRefused: nil,
		MergeWrap:    nil,
	}
}
