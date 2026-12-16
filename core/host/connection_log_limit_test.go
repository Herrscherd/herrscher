package host

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestConnectionLogLimitStopsAtTheCap(t *testing.T) {
	messages := clitext.NewMessages()
	limit, err := connectionLogLimit(messages, i18n.English, strconv.Itoa(connectionLogMaximum))
	if err != nil || limit != connectionLogMaximum {
		t.Fatalf("limit at the cap = %d, %v, want %d", limit, err, connectionLogMaximum)
	}
	_, err = connectionLogLimit(messages, i18n.English, strconv.Itoa(connectionLogMaximum+1))
	if !errors.Is(err, errConnectionLimitMaximum) {
		t.Fatalf("limit above the cap err = %v, want errConnectionLimitMaximum", err)
	}
}

func TestConnectionLogLimitRendersTheValueAndTheCap(t *testing.T) {
	messages := clitext.NewMessages()
	_, err := connectionLogLimit(messages, i18n.English, "abc")
	if !errors.Is(err, errConnectionLimit) {
		t.Fatalf("invalid limit err = %v, want errConnectionLimit", err)
	}
	if !strings.Contains(err.Error(), "abc") {
		t.Fatalf("invalid limit text %q does not name the value given", err.Error())
	}
	over := strconv.Itoa(connectionLogMaximum + 1)
	_, err = connectionLogLimit(messages, i18n.English, over)
	if !errors.Is(err, errConnectionLimitMaximum) {
		t.Fatalf("over the cap err = %v, want errConnectionLimitMaximum", err)
	}
	for _, want := range []string{over, strconv.Itoa(connectionLogMaximum)} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("over the cap text %q does not contain %q", err.Error(), want)
		}
	}
}

func TestConnectionLogLimitEscapesTheValueGiven(t *testing.T) {
	_, err := connectionLogLimit(clitext.NewMessages(), i18n.English, "1\n2")
	if err == nil || strings.Contains(err.Error(), "\n") {
		t.Fatalf("limit with a line break err = %v, want the value rendered on one line", err)
	}
}
