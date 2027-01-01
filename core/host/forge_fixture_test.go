package host

import (
	"github.com/Herrscherd/herrscher-contracts/forge"
)

func testIssueWebhook() *forge.IssueWebhook {
	return &forge.IssueWebhook{
		Route:           "/webhooks/test",
		EventHeader:     "X-Test-Event",
		DeliveryHeader:  "X-Test-Delivery",
		SignatureHeader: "X-Test-Signature",
		SignaturePrefix: "sha256=",
		Parse: func(string, []byte) (forge.IssueAnnouncement, bool, error) {
			return forge.IssueAnnouncement{}, false, nil
		},
	}
}
