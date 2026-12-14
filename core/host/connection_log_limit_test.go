package host

import (
	"errors"
	"strconv"
	"testing"
)

func TestConnectionLogLimitStopsAtTheCap(t *testing.T) {
	messages := newHostMessages()
	limit, err := connectionLogLimit(messages, strconv.Itoa(connectionLogMaximum))
	if err != nil || limit != connectionLogMaximum {
		t.Fatalf("limit at the cap = %d, %v, want %d", limit, err, connectionLogMaximum)
	}
	_, err = connectionLogLimit(messages, strconv.Itoa(connectionLogMaximum+1))
	if !errors.Is(err, errConnectionLimitMaximum) {
		t.Fatalf("limit above the cap err = %v, want errConnectionLimitMaximum", err)
	}
}
