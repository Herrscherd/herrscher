package signinwait_test

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
)

func arrived(next <-chan struct{}) bool {
	select {
	case <-next:
		return true
	default:
		return false
	}
}

func TestASignInReachesEveryoneWhoWaitsForThatPerson(t *testing.T) {
	arrivals := signinwait.NewArrivals()
	first, second, other := arrivals.Next("alex"), arrivals.Next("alex"), arrivals.Next("sam")

	arrivals.Signal("alex")

	if !arrived(first) || !arrived(second) {
		t.Fatal("a wait for alex was not told of the sign in")
	}
	if arrived(other) {
		t.Fatal("a wait for sam was told of the sign in of alex")
	}
}

func TestAWaitOpenedAfterASignInWaitsForTheNextOne(t *testing.T) {
	arrivals := signinwait.NewArrivals()
	arrivals.Next("alex")
	arrivals.Signal("alex")
	arrivals.Signal("alex")

	next := arrivals.Next("alex")
	if arrived(next) {
		t.Fatal("a new wait was ended by an earlier sign in")
	}
	arrivals.Signal("alex")
	if !arrived(next) {
		t.Fatal("the wait was not told of the next sign in")
	}
}
