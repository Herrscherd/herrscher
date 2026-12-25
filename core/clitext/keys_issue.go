package clitext

// The keys of the sessions opened from the issues of a forge.
const (
	IssueTriggerClaimStuck = "cli.issue.trigger.claim_stuck"
	IssueWebhookStopped    = "cli.issue.webhook.stopped"
	IssueWebhookUndeclared = "cli.issue.webhook.undeclared"
)

func issueKeys() map[Key][]string {
	return map[Key][]string{
		IssueTriggerClaimStuck: nil,
		IssueWebhookStopped:    nil,
		IssueWebhookUndeclared: nil,
	}
}
