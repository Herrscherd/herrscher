package home

import "testing"

func TestAnUndeclaredHomeTypeHasNoCapability(t *testing.T) {
	if got := KindOf("inconnu"); got != (Kind{}) {
		t.Fatalf("KindOf(inconnu) = %+v, want no capability", got)
	}
	if KindOf("inconnu").HasChatGateway() {
		t.Fatal("an undeclared home type reports a chat gateway")
	}
}

func TestEachDeclaredHomeTypeHasExactlyItsCapabilities(t *testing.T) {
	cases := []struct {
		homeType string
		want     Kind
	}{
		{Category, Kind{chatGateway: true, channelsUnder: true, canBeHome: true}},
		{Forum, Kind{chatGateway: true, forumPosts: true, canBeHome: true}},
		{Terminal, Kind{channelsUnder: true}},
		{"", Kind{}},
	}
	for _, tc := range cases {
		if got := KindOf(tc.homeType); got != tc.want {
			t.Errorf("KindOf(%q) = %+v, want %+v", tc.homeType, got, tc.want)
		}
	}
}
