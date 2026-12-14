package host

import (
	"errors"
	"strconv"
	"testing"
)

func TestConnectionLogLimitStopsAtTheCap(t *testing.T) {
	limit, err := connectionLogLimit(strconv.Itoa(connectionLogMaximum))
	if err != nil || limit != connectionLogMaximum {
		t.Fatalf("limit at the cap = %d, %v, want %d", limit, err, connectionLogMaximum)
	}
	_, err = connectionLogLimit(strconv.Itoa(connectionLogMaximum + 1))
	if !errors.Is(err, errConnectionLimitMaximum) {
		t.Fatalf("limit above the cap err = %v, want errConnectionLimitMaximum", err)
	}
}
