package host

import (
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestNoticeEmittedBeforeBindReachesTheSocketOnBind(t *testing.T) {
	notices := &sessionNotices{}
	notices.notice(testSession, contracts.Notice{Code: contracts.CodeAccountFallback})

	recorder := &socketRecorder{}
	notices.bind(recorder.record)

	assertNoticeOnSocket(t, recorder, contracts.CodeAccountFallback)
}

func TestNoticesEmittedWhileBindingAreDeliveredOnce(t *testing.T) {
	const emitters = 64
	notices := &sessionNotices{}
	delivered := 0
	start := make(chan struct{})
	var emitting sync.WaitGroup
	for range emitters {
		emitting.Go(func() {
			<-start
			notices.notice(testSession, contracts.Notice{Code: contracts.CodeAccountFallback})
		})
	}
	close(start)
	notices.bind(func(string, contracts.Event) { delivered++ })
	emitting.Wait()

	if delivered != emitters {
		t.Fatalf("delivered %d notices, want %d", delivered, emitters)
	}
}
