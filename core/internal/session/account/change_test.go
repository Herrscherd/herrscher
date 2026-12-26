package account

import "testing"

func TestAccountChangeCarriesOnlyAConversationUnderAnotherAccount(t *testing.T) {
	cases := []struct {
		name    string
		session Session
		change  Change
		carries bool
	}{
		{"no conversation yet", Session{Account: "perso"}, Change{Account: "pro"}, false},
		{"same account", Session{Account: "perso", ResumeToken: "t"}, Change{Account: "perso"}, false},
		{"conversation, other account", Session{Account: "perso", ResumeToken: "t"}, Change{Account: "pro"}, true},
		{"conversation, fresh", Session{Account: "perso", ResumeToken: "t"}, Change{Account: "pro", Fresh: true}, false},
	}
	for _, tc := range cases {
		if got := tc.change.carries(tc.session); got != tc.carries {
			t.Fatalf("%s: carries = %v, want %v", tc.name, got, tc.carries)
		}
	}
}
