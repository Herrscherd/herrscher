package skilllibrary

import (
	"slices"
	"testing"
	"testing/fstest"
)

const checkSecretValue = "S3cr3tPassw0rdValue1"

func skillTree(text string) fstest.MapFS {
	return fstest.MapFS{"SKILL.md": {Data: []byte("---\nname: demo\ndescription: a test skill\n---\n" + text)}}
}

func TestAProposalOfAValidSkillPassesEveryCheck(t *testing.T) {
	got := passedChecks("demo", skillTree("plain text"), skillTree("plain text"))
	want := []string{CheckFrontmatter, CheckSecrets, CheckLinks}
	if !slices.Equal(got, want) {
		t.Fatalf("passedChecks = %v, want %v", got, want)
	}
}

func TestAProposalWithoutANameFailsTheFrontmatterCheckOnly(t *testing.T) {
	proposed := fstest.MapFS{"SKILL.md": {Data: []byte("---\ndescription: a test skill\n---\nx")}}
	got := passedChecks("demo", proposed, skillTree("x"))
	if slices.Contains(got, CheckFrontmatter) || !slices.Contains(got, CheckSecrets) {
		t.Fatalf("passedChecks = %v, want secrets and links without frontmatter", got)
	}
}

func TestAProposalHoldingASecretFailsTheSecretsCheck(t *testing.T) {
	got := passedChecks("demo", skillTree("export DB_PASSWORD=\""+checkSecretValue+"\""), skillTree("plain"))
	if slices.Contains(got, CheckSecrets) || !slices.Contains(got, CheckFrontmatter) {
		t.Fatalf("passedChecks = %v, want frontmatter without secrets", got)
	}
}

func TestALinkAlreadyInTheCurrentVersionDoesNotFailTheLinksCheck(t *testing.T) {
	got := passedChecks("demo", skillTree("see https://docs.test/a"), skillTree("see https://docs.test/b"))
	if !slices.Contains(got, CheckLinks) {
		t.Fatalf("passedChecks = %v, want links: the host was already in the current version", got)
	}
}

func TestANewLinkHostFailsTheLinksCheck(t *testing.T) {
	got := passedChecks("demo", skillTree("see https://new.test/a"), skillTree("plain"))
	if slices.Contains(got, CheckLinks) {
		t.Fatalf("passedChecks = %v, want no links for a new host", got)
	}
}

func TestAnUnreadableCurrentVersionHidesTheLinksCheck(t *testing.T) {
	current := fstest.MapFS{"SKILL.md": {Data: []byte("---\nname: demo\ndescription: a test skill\n---\n")}, "big.bin": {Data: []byte("\x00\x01 binary payload held here\x02 more bytes")}}
	got := passedChecks("demo", skillTree("plain"), current)
	if !slices.Contains(got, CheckSecrets) || slices.Contains(got, CheckLinks) {
		t.Fatalf("passedChecks = %v, want secrets without links", got)
	}
}

func TestABinaryFileHidesTheSecretsAndLinksChecks(t *testing.T) {
	proposed := skillTree("plain")
	proposed["logo.bin"] = &fstest.MapFile{Data: []byte("\x00\x01 " + checkSecretValue + "\x02")}
	got := passedChecks("demo", proposed, skillTree("plain"))
	if slices.Contains(got, CheckSecrets) || slices.Contains(got, CheckLinks) || !slices.Contains(got, CheckFrontmatter) {
		t.Fatalf("passedChecks = %v, want frontmatter only", got)
	}
}

func TestNoPassedCheckIsAnEmptyNil(t *testing.T) {
	proposed := fstest.MapFS{"SKILL.md": {Data: []byte("no frontmatter")}}
	got := passedChecks("demo", proposed, skillTree("x"))
	if got == nil {
		t.Fatal("passedChecks = nil, want a non-nil empty list")
	}
}
