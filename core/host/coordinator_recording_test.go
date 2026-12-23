package host

import (
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestDelegateRecordingRunsTheHookBeforeTheTaskIsSent(t *testing.T) {
	var events []string
	c := newPostureCoordinator(&events, &fakeCloser{}, func(string, string) error { return nil })

	worker, err := c.DelegateRecording(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "relis la demande",
	}, func(reviewer string) error {
		events = append(events, "record:"+reviewer)
		return nil
	})
	if err != nil {
		t.Fatalf("delegate recording: %v", err)
	}
	want := []string{"record:" + worker, "seed:" + worker}
	if !slices.Equal(events, want) {
		t.Fatalf("the reviewer must be recorded before the task is sent: got %v, want %v", events, want)
	}
}
