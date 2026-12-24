package clitext

// Keys of the refusals of a seal.
const (
	SealRefused = "cli.seal.refused"
	SealWrap    = "cli.seal.wrap"
)

func sealKeys() map[Key][]string {
	return map[Key][]string{
		SealRefused: nil,
		SealWrap:    nil,
	}
}
