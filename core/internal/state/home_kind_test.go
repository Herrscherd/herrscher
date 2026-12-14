package state

import "testing"

func TestAnUndeclaredHomeTypeHasNoCapability(t *testing.T) {
	if got := KindOfHome("inconnu"); got != (HomeKind{}) {
		t.Fatalf("KindOfHome(inconnu) = %+v, want no capability", got)
	}
	if KindOfHome("inconnu").HasChatGateway() {
		t.Fatal("an undeclared home type reports a chat gateway")
	}
}

func TestEachDeclaredHomeTypeHasExactlyItsCapabilities(t *testing.T) {
	cases := []struct {
		homeType string
		want     HomeKind
	}{
		{HomeCategory, HomeKind{chatGateway: true, channelsUnder: true, canBeHome: true}},
		{HomeForum, HomeKind{chatGateway: true, forumPosts: true, canBeHome: true}},
		{HomeTerminal, HomeKind{channelsUnder: true}},
	}
	for _, tc := range cases {
		if got := KindOfHome(tc.homeType); got != tc.want {
			t.Errorf("KindOfHome(%q) = %+v, want %+v", tc.homeType, got, tc.want)
		}
	}
}
