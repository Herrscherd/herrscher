package main

import (
	"regexp"
	"strings"
	"testing"
)

func TestPromptOf(t *testing.T) {
	cases := []struct {
		name      string
		cmd       string
		args      []string
		want      string
		wantOK    bool
	}{
		{"espace dans l'argument", "lis le thread X", nil, "lis le thread X", true},
		{"argument à espace puis positionnels", "lis le thread", []string{"en", "entier"}, "lis le thread en entier", true},
		{"tabulation compte comme espace", "lis\tle thread", nil, "lis\tle thread", true},
		{"saut de ligne compte comme espace", "lis\nle thread", nil, "lis\nle thread", true},
		{"-p force un mot seul", "-p", []string{"refactor"}, "refactor", true},
		{"--prompt force un mot seul", "--prompt", []string{"refactor"}, "refactor", true},
		{"-p joint ses arguments", "-p", []string{"lis", "le", "thread"}, "lis le thread", true},
		{"-p nu est un prompt vide", "-p", nil, "", true},
		{"-p blanc est un prompt vide", "-p", []string{"   "}, "", true},
		{"--print demande stdout", "--print", []string{"lis", "le", "thread"}, "lis le thread", true},
		{"--print force un mot seul", "--print", []string{"refactor"}, "refactor", true},
		{"--print nu est un prompt vide", "--print", nil, "", true},
		{"verbe d'un mot", "sesion", nil, "", false},
		{"verbe avec sous-commande", "session", []string{"list"}, "", false},
		{"flag inconnu", "-x", nil, "", false},
		{"flag long inconnu", "--config", []string{"x.json"}, "", false},
		{"argument entièrement blanc", "   ", nil, "", false},
		{"argument vide", "", nil, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := promptOf(tc.cmd, tc.args)
			if ok != tc.wantOK {
				t.Fatalf("promptOf(%q, %v) ok = %v, want %v", tc.cmd, tc.args, ok, tc.wantOK)
			}
			if got.Text != tc.want {
				t.Fatalf("promptOf(%q, %v) = %q, want %q", tc.cmd, tc.args, got.Text, tc.want)
			}
		})
	}
}

var sessionNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func TestSessionNameForIsAlwaysAValidSlug(t *testing.T) {
	prompts := []string{
		"Va lire le thread Guide de l'aventurier",
		"REFACTOR the whole thing!!!",
		"a",
		"🔥🔥🔥",
		"日本語だけ",
		"   ",
		"",
		strings.Repeat("mot ", 60),
		"--not-a-flag mais du texte",
		"___",
	}
	for _, p := range prompts {
		name := sessionNameFor(p)
		if !sessionNameRe.MatchString(name) {
			t.Fatalf("sessionNameFor(%q) = %q, which the session-name guard rejects", p, name)
		}
	}
}

func TestSessionNameForKeepsTheOpeningWords(t *testing.T) {
	name := sessionNameFor("Va lire le thread Guide de l'aventurier et propose un plan")
	if !strings.HasPrefix(name, "va-lire-thread-guide-l-aventurier-") {
		t.Fatalf("name = %q, want it to open on the first five content words", name)
	}
}

func TestSessionNameForDistinguishesPromptsSharingAnOpening(t *testing.T) {
	a := sessionNameFor("please read the auth module and propose a split")
	b := sessionNameFor("please read the auth module and write tests")
	stem := func(s string) string { return s[:strings.LastIndex(s, "-")] }
	if stem(a) == stem(b) {
		t.Fatalf("both prompts named %q; the name must carry what differs", stem(a))
	}
	if !strings.HasPrefix(a, "read-auth-module-propose-split-") {
		t.Fatalf("a = %q, want the content words", a)
	}
	if !strings.HasPrefix(b, "read-auth-module-write-tests-") {
		t.Fatalf("b = %q, want the content words", b)
	}
}

func TestSessionNameForFoldsAccents(t *testing.T) {
	name := sessionNameFor("Résume la discussion et détaille les décisions")
	if !strings.HasPrefix(name, "resume-discussion-detaille-decisions-") {
		t.Fatalf("name = %q, want the accents folded rather than punched out", name)
	}
}

func TestSessionNameForKeepsFillerWhenThatIsAllThereIs(t *testing.T) {
	name := sessionNameFor("please can you")
	if !strings.HasPrefix(name, "please-can-you-") {
		t.Fatalf("name = %q, want the words back when filtering empties them", name)
	}
}

func TestSessionNameForFallsBackWhenNothingSurvives(t *testing.T) {
	name := sessionNameFor("🔥🔥🔥")
	if !strings.HasPrefix(name, "s-") {
		t.Fatalf("name = %q, want the s- fallback when no character is usable", name)
	}
}

func TestSessionNameForIsUniquePerCall(t *testing.T) {
	p := "lis le thread"
	if a, b := sessionNameFor(p), sessionNameFor(p); a == b {
		t.Fatalf("two calls both gave %q; session create refuses a name already taken", a)
	}
}
