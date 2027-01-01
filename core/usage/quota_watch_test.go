package usage

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func announcedArgs(notices []contracts.Notice) []string {
	var lines []string
	for _, notice := range notices {
		words := []string{fmt.Sprint(notice.Code)}
		for _, arg := range notice.Args {
			words = append(words, fmt.Sprintf("%s=%v", arg.Name(), arg.Value()))
		}
		lines = append(lines, strings.Join(words, " "))
	}
	return lines
}

func lowQuotaLine(backend, account, percent string) string {
	return fmt.Sprintf("%v Backend=%s Account=%s Percent=%s", contracts.CodeQuotaLow, backend, account, percent)
}

func TestQuotaLowIsAnnouncedOncePerWindowReset(t *testing.T) {
	var got []contracts.Notice
	watch := NewQuotaWatch(nil, func(notice contracts.Notice) { got = append(got, notice) })
	reset := time.Date(2026, time.December, 18, 12, 0, 0, 0, time.UTC)
	low := readingAt(LimitsReady, 95, reset)
	nextWindow := readingAt(LimitsReady, 92, reset.Add(5*time.Hour))
	belowThreshold := readingAt(LimitsReady, 89, reset.Add(10*time.Hour))

	for _, reading := range [][]AccountLimits{low, low, belowThreshold, nextWindow, nextWindow} {
		watch.observe(reading)
	}

	want := []string{lowQuotaLine("vendora", "main", "95"), lowQuotaLine("vendora", "main", "92")}
	if lines := announcedArgs(got); !slices.Equal(lines, want) {
		t.Fatalf("announced %q, want one notice per window: %q", lines, want)
	}
}

func TestTheOwnLoginOfAVendorIsAnnouncedUnderTheNameOfTheVendor(t *testing.T) {
	var got []contracts.Notice
	reading := readingAt(LimitsReady, 95, time.Time{})
	reading[0].Account = ""
	NewQuotaWatch(nil, func(notice contracts.Notice) { got = append(got, notice) }).observe(reading)
	if lines := announcedArgs(got); !slices.Equal(lines, []string{lowQuotaLine("vendora", "vendora", "95")}) {
		t.Fatalf("announced %q, want the vendor in place of the account", lines)
	}
}

func TestTheQuotaWatchReadsTheLimitsEveryFiveMinutes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		reads := 0
		done := make(chan struct{})
		go func() {
			defer close(done)
			NewQuotaWatch(func(context.Context) []AccountLimits {
				reads++
				return nil
			}, nil).Run(ctx)
		}()
		time.Sleep(2*quotaWatchEvery + time.Minute)
		cancel()
		<-done
		if reads != 2 {
			t.Fatalf("read the limits %d times, want once per period", reads)
		}
	})
}
