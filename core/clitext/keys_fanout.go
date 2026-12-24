package clitext

// Keys of the fanout failures.
const (
	FanoutWrap = "cli.fanout.wrap"
)

func fanoutKeys() map[Key][]string {
	return map[Key][]string{
		FanoutWrap: nil,
	}
}
