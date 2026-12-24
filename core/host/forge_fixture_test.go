package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
)

func testIssueWebhook() *contracts.IssueWebhook {
	return &contracts.IssueWebhook{
		Route:           "/webhooks/test",
		EventHeader:     "X-Test-Event",
		DeliveryHeader:  "X-Test-Delivery",
		SignatureHeader: "X-Test-Signature",
		SignaturePrefix: "sha256=",
		Parse: func(string, []byte) (contracts.IssueAnnouncement, bool, error) {
			return contracts.IssueAnnouncement{}, false, nil
		},
	}
}
