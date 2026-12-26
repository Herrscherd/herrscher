package coordination

import "testing"

func TestPickAgentScoresTags(t *testing.T) {
	roster := []Agent{
		{Name: "netter", Tags: []string{"network", "sockets"}},
		{Name: "scripter", Tags: []string{"lua", "roblox"}},
	}
	got, ok := pickAgent(roster, "Implémente le module network avec des sockets")
	if !ok || got.Name != "netter" {
		t.Fatalf("pickAgent = %q,%v want netter,true", got.Name, ok)
	}
}

func TestPickAgentNoMatchRefuses(t *testing.T) {
	roster := []Agent{{Name: "scripter", Tags: []string{"lua"}}}
	if got, ok := pickAgent(roster, "écris de la doc en markdown"); ok {
		t.Fatalf("pickAgent = %q,true want _,false", got.Name)
	}
}

func TestPickAgentTieBreaksByName(t *testing.T) {
	roster := []Agent{
		{Name: "alpha", Tags: []string{"lua"}},
		{Name: "beta", Tags: []string{"lua"}},
	}
	if got, _ := pickAgent(roster, "un module lua"); got.Name != "alpha" {
		t.Fatalf("pickAgent tie = %q want alpha", got.Name)
	}
}

func TestPickAgentHighestScoreWins(t *testing.T) {
	roster := []Agent{
		{Name: "alpha", Tags: []string{"lua"}},
		{Name: "beta", Tags: []string{"lua", "roblox"}},
	}
	if got, _ := pickAgent(roster, "module lua pour roblox"); got.Name != "beta" {
		t.Fatalf("pickAgent = %q want beta", got.Name)
	}
}

func TestPickAgentCaseAndPunctuationInsensitive(t *testing.T) {
	roster := []Agent{{Name: "netter", Tags: []string{"http"}}}
	if got, ok := pickAgent(roster, "gère le HTTP, stp."); !ok || got.Name != "netter" {
		t.Fatalf("pickAgent = %q,%v want netter,true", got.Name, ok)
	}
}

func TestPickAgentMatchesAccentedTag(t *testing.T) {
	roster := []Agent{{Name: "netter", Tags: []string{"réseau"}}}
	if got, ok := pickAgent(roster, "écris le module réseau"); !ok || got.Name != "netter" {
		t.Fatalf("pickAgent = %q,%v want netter,true", got.Name, ok)
	}
}

func TestPickAgentEmptyRosterRefuses(t *testing.T) {
	if _, ok := pickAgent(nil, "n'importe quoi"); ok {
		t.Fatal("pickAgent(nil) = ok, want !ok")
	}
}

func TestPickAgentIgnoresUntaggedAgents(t *testing.T) {
	roster := []Agent{
		{Name: "bare"},
		{Name: "netter", Tags: []string{"network"}},
	}
	if got, ok := pickAgent(roster, "un peu de network"); !ok || got.Name != "netter" {
		t.Fatalf("pickAgent = %q,%v want netter,true", got.Name, ok)
	}
}
