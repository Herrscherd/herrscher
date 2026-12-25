package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestParseAttachmentPathsEncodesAwkwardNames(t *testing.T) {
	atts, err := parseAttachmentPaths(clitext.NewMessages(), `["/tmp/a b#c?.png","/tmp/plain.pdf"]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(atts) != 2 {
		t.Fatalf("got %d attachments, want 2", len(atts))
	}
	if atts[0].URL != "file:///tmp/a%20b%23c%3F.png" {
		t.Errorf("url = %q", atts[0].URL)
	}
	if atts[0].Filename != "a b#c?.png" {
		t.Errorf("filename = %q", atts[0].Filename)
	}
}

func TestParseAttachmentPathsRejectsNonJSON(t *testing.T) {
	if _, err := parseAttachmentPaths(clitext.NewMessages(), "/tmp/a.png,/tmp/b.png"); err == nil {
		t.Fatal("a bare comma list must be refused, not silently read as one path")
	}
	if atts, err := parseAttachmentPaths(clitext.NewMessages(), ""); err != nil || atts != nil {
		t.Fatalf("empty = %v, %v; want no attachments and no error", atts, err)
	}
}
