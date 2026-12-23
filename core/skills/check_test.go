package skills

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const validSkillMD = "---\nname: pdf-fill\ndescription: fill PDFs\n---\nstep one\n"

func skillFiles(extra map[string]string) fstest.MapFS {
	files := fstest.MapFS{skillFile: &fstest.MapFile{Data: []byte(validSkillMD)}}
	for name, body := range extra {
		files[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return files
}

func checkPdfFill(files fs.FS) Report {
	return Check(files, "pdf-fill")
}

func kindsOf(report Report) []Kind {
	var kinds []Kind
	for _, finding := range report.Findings() {
		kinds = append(kinds, finding.Kind)
	}
	return kinds
}

func findingsText(report Report) string {
	return fmt.Sprintf("%v %+v", report.Findings(), report.Err())
}

func TestCheckRefusesInvalidFrontmatter(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []Kind
	}{
		{"absent", "step one\n", []Kind{FrontmatterAbsent}},
		{"unclosed", "---\nname: pdf-fill\ndescription: fill PDFs\n", []Kind{FrontmatterUnclosed}},
		{"name missing", "---\ndescription: fill PDFs\n---\n", []Kind{NameMissing}},
		{"name empty", "---\nname:\ndescription: fill PDFs\n---\n", []Kind{NameMissing}},
		{"name uppercase", "---\nname: PDF-fill\ndescription: fill PDFs\n---\n", []Kind{NameInvalid}},
		{"name too long", "---\nname: " + strings.Repeat("a", 65) + "\ndescription: fill PDFs\n---\n", []Kind{NameInvalid}},
		{"name with underscore", "---\nname: pdf_fill\ndescription: fill PDFs\n---\n", []Kind{NameInvalid}},
		{"name differs", "---\nname: other\ndescription: fill PDFs\n---\n", []Kind{NameMismatch}},
		{"description missing", "---\nname: pdf-fill\n---\n", []Kind{DescriptionMissing}},
		{"description blank", "---\nname: pdf-fill\ndescription:    \n---\n", []Kind{DescriptionEmpty}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := checkPdfFill(fstest.MapFS{skillFile: &fstest.MapFile{Data: []byte(tt.content)}})
			if got := kindsOf(report); !slices.Equal(got, tt.want) {
				t.Fatalf("findings = %v, want %v", got, tt.want)
			}
			if !report.Blocks() || !errors.Is(report.Err(), ErrRefused) {
				t.Fatalf("report must block with ErrRefused, got %v", report.Err())
			}
		})
	}
}

func TestCheckLocatesNameMismatchOnItsLine(t *testing.T) {
	report := checkPdfFill(fstest.MapFS{skillFile: &fstest.MapFile{Data: []byte("---\ndescription: fill PDFs\nname: other\n---\n")}})
	findings := report.Findings()
	if len(findings) != 1 || findings[0].File != skillFile || findings[0].Line != 3 {
		t.Fatalf("want one name-mismatch at SKILL.md:3, got %+v", findings)
	}
}

func TestCheckAcceptsValidSkill(t *testing.T) {
	report := checkPdfFill(skillFiles(map[string]string{"notes/extra.md": "plain text\n"}))
	if report.Blocks() || len(report.Findings()) != 0 || report.Err() != nil {
		t.Fatalf("valid skill refused: %+v", report.Findings())
	}
}

func TestCheckAcceptsSubstitutionMarkers(t *testing.T) {
	body := strings.Join([]string{
		"Set TOKEN=<your-token> in the shell.",
		"Or password=$PASSWORD from the environment.",
		"Send Authorization: Bearer $KEY with each call.",
		"Template api_key={{ .Key }} is filled later.",
		"Export api_key=${API_KEY}",
	}, "\n")
	report := checkPdfFill(skillFiles(map[string]string{"guide.md": body}))
	if report.Blocks() || len(report.Findings()) != 0 {
		t.Fatalf("substitution markers must not block, got %+v", report.Findings())
	}
}

func TestCheckRefusesCredentialsWithoutLeakingThem(t *testing.T) {
	token := "xo" + "xb-1234567890abcdefghij"
	tests := []struct {
		name  string
		files fstest.MapFS
		want  Finding
	}{
		{
			name: "in SKILL.md",
			files: fstest.MapFS{
				skillFile: &fstest.MapFile{Data: []byte("---\nname: pdf-fill\ndescription: fill PDFs\n---\nUse " + token + " here.\n")},
			},
			want: Finding{Kind: Secret, File: skillFile, Line: 5},
		},
		{
			name:  "in an annex file",
			files: skillFiles(map[string]string{"scripts/setup.sh": "#!/bin/sh\nexport TOKEN=" + token + "\n"}),
			want:  Finding{Kind: Secret, File: "scripts/setup.sh", Line: 2},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := checkPdfFill(tt.files)
			if !slices.Contains(report.Findings(), tt.want) {
				t.Fatalf("want %+v among %+v", tt.want, report.Findings())
			}
			if !report.Blocks() || !errors.Is(report.Err(), ErrRefused) {
				t.Fatalf("a credential must block, got %v", report.Err())
			}
			if text := findingsText(report); strings.Contains(text, "1234567890abcdefghij") || strings.Contains(text, token) {
				t.Fatalf("credential value leaked into report: %s", text)
			}
		})
	}
}

func TestCheckIgnoresBinaryFiles(t *testing.T) {
	token := "xo" + "xb-1234567890abcdefghij"
	report := checkPdfFill(skillFiles(map[string]string{"logo.bin": "\x00\x01" + token}))
	if len(report.Findings()) != 0 {
		t.Fatalf("binary file must be skipped, got %+v", report.Findings())
	}
}

func TestCheckRefusesOversizedTextFile(t *testing.T) {
	report := checkPdfFill(skillFiles(map[string]string{"big.txt": strings.Repeat("a", maxCheckedFileBytes+1)}))
	if got := kindsOf(report); !slices.Equal(got, []Kind{Bounded}) {
		t.Fatalf("findings = %v, want [bounded]", got)
	}
}

func TestCheckRefusesTooManyFiles(t *testing.T) {
	extra := make(map[string]string, maxCheckedFiles)
	for idx := range maxCheckedFiles {
		extra[fmt.Sprintf("f%03d.txt", idx)] = "x\n"
	}
	report := checkPdfFill(skillFiles(extra))
	if got := kindsOf(report); !slices.Equal(got, []Kind{Bounded}) {
		t.Fatalf("findings = %v, want [bounded]", got)
	}
}

func TestCheckRefusesSymlinkWithoutFollowingIt(t *testing.T) {
	files := skillFiles(nil)
	files["passwd"] = &fstest.MapFile{Data: []byte("/etc/passwd"), Mode: fs.ModeSymlink}
	report := checkPdfFill(files)
	if got := kindsOf(report); !slices.Equal(got, []Kind{SpecialFile}) {
		t.Fatalf("findings = %v, want [special-file]", got)
	}
}

func TestCheckReportsUnreadableFile(t *testing.T) {
	files := skillFiles(map[string]string{"locked.md": "x\n"})
	report := checkPdfFill(failingOpen{MapFS: files, name: "locked.md"})
	if got := kindsOf(report); !slices.Equal(got, []Kind{Unreadable}) {
		t.Fatalf("findings = %v, want [unreadable]", got)
	}
}

type failingOpen struct {
	fstest.MapFS

	name string
}

func (f failingOpen) Open(name string) (fs.File, error) {
	if name == f.name {
		return nil, fs.ErrPermission
	}
	return f.MapFS.Open(name)
}

func TestCheckReportsOutboundLinksWithoutBlocking(t *testing.T) {
	body := "intro\nsee https://example.com/docs and http://internal.test:8080/x\n"
	report := checkPdfFill(skillFiles(map[string]string{"links.md": body}))
	want := []Finding{
		{Kind: Link, File: "links.md", Line: 2, Host: "example.com"},
		{Kind: Link, File: "links.md", Line: 2, Host: "internal.test"},
	}
	if !slices.Equal(report.Findings(), want) {
		t.Fatalf("findings = %+v, want %+v", report.Findings(), want)
	}
	if report.Blocks() || report.Err() != nil {
		t.Fatalf("links must never block, got %v", report.Err())
	}
}

func TestCheckAcceptsRepoSkills(t *testing.T) {
	entries, err := os.ReadDir("../../skills")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("no repo skills to check")
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		report := Check(os.DirFS(filepath.Join("..", "..", "skills", entry.Name())), entry.Name())
		if report.Blocks() {
			t.Errorf("repo skill %s refused: %v", entry.Name(), report.Err())
		}
	}
}

func TestCheckRefusesTooMuchText(t *testing.T) {
	chunk := strings.Repeat("a", maxCheckedFileBytes)
	extra := make(map[string]string, 5)
	for idx := range 5 {
		extra[fmt.Sprintf("part%d.txt", idx)] = chunk
	}
	report := checkPdfFill(skillFiles(extra))
	if got := kindsOf(report); !slices.Contains(got, Bounded) {
		t.Fatalf("findings = %v, want a bounded finding for more than %d bytes", got, maxCheckedTotalBytes)
	}
}

func TestCheckRefusesMissingSkillFile(t *testing.T) {
	report := checkPdfFill(fstest.MapFS{"notes.md": &fstest.MapFile{Data: []byte("text\n")}})
	if got := kindsOf(report); !slices.Equal(got, []Kind{FrontmatterAbsent}) {
		t.Fatalf("findings = %v, want [frontmatter-absent]", got)
	}
}
