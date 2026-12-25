package reviewloop

import (
	"testing"
	"time"
)

func TestReviewPositionOfAnotherRequestStartsEmpty(t *testing.T) {
	position := Position{Number: 7, Marks: map[string]Mark{"t1": {At: time.Unix(30, 0)}}, Pending: []Pending{{Thread: "t1"}}}

	other := position.ForRequest(8)
	if other.Number != 8 || other.Pending != nil || other.Marks != nil {
		t.Fatalf("ForRequest(8) = %+v, want an empty position of request 8", other)
	}
	if got := position.ForRequest(7); !got.Equal(position) {
		t.Fatalf("ForRequest(7) = %+v, want the recorded position", got)
	}
}
