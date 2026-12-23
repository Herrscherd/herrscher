package manager

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestCheckGatewaySalonRefusesWhatCannotHoldAConversation(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	admin := &fakeChannelAdmin{kinds: map[string]string{
		"category": state.HomeCategory,
		"forum":    state.HomeForum,
		"text":     "",
	}}
	h.gatewayAdmins = map[string]contracts.ChannelAdmin{"chat": admin}
	cases := []struct {
		name    string
		channel string
		refused bool
	}{
		{name: "a category is refused", channel: "category", refused: true},
		{name: "a forum is refused", channel: "forum", refused: true},
		{name: "a text channel is accepted", channel: "text"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := h.CheckGatewaySalon(context.Background(), "chat", tc.channel)
			if tc.refused && !errors.Is(err, ErrSalonNotText) {
				t.Fatalf("CheckGatewaySalon(%s) = %v, want ErrSalonNotText", tc.channel, err)
			}
			if !tc.refused && err != nil {
				t.Fatalf("CheckGatewaySalon(%s) = %v, want nil", tc.channel, err)
			}
		})
	}
}
