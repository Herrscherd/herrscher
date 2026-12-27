package memorylink

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	transport "github.com/Herrscherd/herrscher-transport"
)

func TestAwaitMemoryWakesWhenAnAnnouncementArrives(t *testing.T) {
	watch := newAnnouncedMemories("", func(string) bool { return true }, func(error) {})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	type outcome struct {
		announced transport.Announcement
		err       error
	}
	done := make(chan outcome, 1)
	go func() {
		announced, err := quickResolver(t, "").awaitMemory(ctx, watch)
		done <- outcome{announced, err}
	}()

	watch.record(transport.Announcement{
		InstanceID: "memory-1",
		GrpcAddr:   "10.0.0.7:7000",
		Kind:       "memory",
		Category:   contracts.CategoryMemory,
	})

	got := <-done
	if got.err != nil {
		t.Fatalf("awaitMemory returned %v, want the announced memory", got.err)
	}
	if got.announced.InstanceID != "memory-1" {
		t.Fatalf("awaitMemory = %v, want the memory announcement", got.announced)
	}
}

func TestAnAnnouncementOfAnotherCategoryIsNotTheMemory(t *testing.T) {
	watch := newAnnouncedMemories("", func(string) bool { return true }, func(error) {})
	watch.record(transport.Announcement{
		InstanceID: "backend-0",
		GrpcAddr:   "10.0.0.7:7000",
		Kind:       "banyan",
		Category:   contracts.CategoryBackend,
	})
	if heard := watch.memory(); heard.found() {
		t.Fatalf("memory = %v, want none among the announcements of other categories", heard.announced)
	}
}

func TestRecordSignalsTheWaitingResolver(t *testing.T) {
	watch := newAnnouncedMemories("", func(string) bool { return true }, func(error) {})
	watch.record(transport.Announcement{
		InstanceID: "memory-1",
		GrpcAddr:   "10.0.0.7:7000",
		Kind:       "memory",
		Category:   contracts.CategoryMemory,
	})
	select {
	case <-watch.arrived:
	default:
		t.Fatal("an accepted announcement must wake a resolver waiting for entries")
	}
}

func TestRecordRefusesAnAnnouncementItCannotDial(t *testing.T) {
	const refusedAddr = "10.0.0.7:7000"
	usable := transport.Announcement{
		InstanceID: "memory-1",
		GrpcAddr:   "127.0.0.1:7000",
		Kind:       "memory",
		Category:   contracts.CategoryMemory,
	}
	cases := map[string]struct {
		spoil func(*transport.Announcement)
		want  error
	}{
		"no instance id":  {func(a *transport.Announcement) { a.InstanceID = "" }, errUnusableAnnouncement},
		"no category":     {func(a *transport.Announcement) { a.Category = "" }, errUnusableAnnouncement},
		"no address":      {func(a *transport.Announcement) { a.GrpcAddr = "" }, errUnusableAnnouncement},
		"no host":         {func(a *transport.Announcement) { a.GrpcAddr = ":7000" }, errUnusableAnnouncement},
		"no port":         {func(a *transport.Announcement) { a.GrpcAddr = "127.0.0.1:" }, errUnusableAnnouncement},
		"refused address": {func(a *transport.Announcement) { a.GrpcAddr = refusedAddr }, errAddrRefused},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var rejected error
			watch := newAnnouncedMemories("", func(addr string) bool { return addr != refusedAddr }, func(err error) { rejected = err })
			announcement := usable
			tc.spoil(&announcement)
			watch.record(announcement)
			if !errors.Is(rejected, tc.want) {
				t.Fatalf("rejected with %v, want %v", rejected, tc.want)
			}
			if heard := watch.memory(); heard.found() {
				t.Fatalf("a rejected announcement was kept: %v", heard.announced)
			}
		})
	}
}
