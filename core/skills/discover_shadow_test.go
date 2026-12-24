package skills

import "testing"

func TestDiscoverLetsTheFirstRootShadowASameNamedCopy(t *testing.T) {
	learned := t.TempDir()
	library := t.TempDir()
	writeSkill(t, learned, "deploy", "name: deploy\ndescription: learned deploy\n", "learned step\n")
	writeSkill(t, library, "deploy", "name: deploy\ndescription: promoted deploy\n", "promoted step\n")

	got := Discover([]string{learned, library})
	if len(got) != 1 {
		t.Fatalf("want one skill for the shared name, got %+v", got)
	}
	if got[0].Description != "learned deploy" {
		t.Fatalf("the first root must shadow the later copy, got %q", got[0].Description)
	}
	body, err := got[0].Body()
	if err != nil || body != "learned step\n" {
		t.Fatalf("Body() = %q, %v; want the learned body", body, err)
	}
}
