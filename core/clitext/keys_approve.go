package clitext

const (
	ApproveAskUnauthenticated = "cli.approve.ask_unauthenticated"
	ApproveWaitTruncated      = "cli.approve.wait_truncated"
)

func approveKeys() map[Key][]string {
	return map[Key][]string{
		ApproveAskUnauthenticated: {ParamName},
		ApproveWaitTruncated:      {ParamBound, ParamWait},
	}
}
