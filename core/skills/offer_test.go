package skills

import (
	"slices"
	"testing"
)

func TestOfferedKeepsTheFirstSkillOfEachNameASessionSearches(t *testing.T) {
	learned := func(key string) Candidate {
		return Candidate{Key: key, Name: LearnedName(key), Origin: OriginLearned, Projected: true}
	}
	installed := Candidate{Key: "deploy", Name: "deploy", Origin: OriginInstalled}
	configured := Candidate{Key: "/srv/deploy", Name: "deploy", Origin: OriginConfigured}
	unprojected := learned("projects/p/skills/deploy")
	unprojected.Projected = false
	cases := map[string]struct {
		candidates []Candidate
		want       []bool
	}{
		"an installed skill hides a configured one":            {[]Candidate{configured, installed}, []bool{false, true}},
		"a shared learned skill hides the installed one":       {[]Candidate{installed, learned("projects/p/skills/deploy")}, []bool{false, true}},
		"a learned skill left unprojected hides nothing":       {[]Candidate{unprojected, installed}, []bool{false, true}},
		"an agent's own skill leaves the installed one":        {[]Candidate{learned("agents/a/skills/deploy"), installed}, []bool{true, true}},
		"an agent's own skill leaves the shared one to others": {[]Candidate{learned("projects/p/skills/deploy"), learned("agents/a/skills/deploy")}, []bool{true, true}},
		"two agents each keep their own":                       {[]Candidate{learned("agents/a/skills/deploy"), learned("agents/b/skills/deploy")}, []bool{true, true}},
		"the first shared key wins":                            {[]Candidate{learned("projects/q/skills/deploy"), learned("projects/p/skills/deploy")}, []bool{false, true}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := Offered(tc.candidates); !slices.Equal(got, tc.want) {
				t.Fatalf("Offered(%+v) = %v, want %v", tc.candidates, got, tc.want)
			}
		})
	}
}
