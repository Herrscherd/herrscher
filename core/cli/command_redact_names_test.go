package cli

import "testing"

func TestEveryNameTheSegmentRulesAcceptMayNameASecret(t *testing.T) {
	names := []string{"mysql-pwd", "sshpass"}
	names = append(names, secretExactSegments()...)
	for _, prefix := range secretPrefixSegments() {
		names = append(names, prefix+"ation")
	}
	for _, suffix := range secretSuffixSegments() {
		names = append(names, "db-"+suffix)
	}
	for _, name := range names {
		if !namesSecret(name) {
			t.Fatalf("namesSecret rejects %q, which is in the secret vocabulary", name)
		}
		if !mayNameSecret(name) {
			t.Fatalf("mayNameSecret rejects %q, which namesSecret accepts: a secret named that way would escape the prefilter", name)
		}
	}
}
