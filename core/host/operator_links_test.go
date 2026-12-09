package host

import (
	"context"
	"testing"
	"time"
)

func TestAStalledOperatorWithdrawReturnsWithinItsBound(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	links := &operatorLinks{wait: 100 * time.Millisecond}
	links.withdraws = []func(context.Context) bool{func(context.Context) bool {
		<-release
		return true
	}}
	returned := make(chan bool, 1)
	go func() { returned <- links.withdraw(context.Background()) }()
	select {
	case withdrawn := <-returned:
		if withdrawn {
			t.Fatal("withdraw of a stalled operator post = true, want false: the link stays")
		}
	case <-time.After(time.Second):
		t.Fatal("withdraw of a stalled operator post did not return within its bound")
	}
}
