package host

import (
	"testing"
	"testing/synctest"
)

func TestAnOfferWaitingForAPollDoesNotDelayTheWebhookAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var opening webhookOpenings
		release := make(chan struct{})
		executed := false
		claim := func() (func(), error) {
			<-release
			return func() { executed = true }, nil
		}
		if err := opening.admit(claim); err != nil {
			t.Fatal(err)
		}
		close(release)
		opening.close()
		if !executed {
			t.Fatal("the offer's opening never ran")
		}
	})
}
