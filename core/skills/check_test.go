package skills

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"unicode/utf16"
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

func TestCheckScansBinaryFilesForTokensOnly(t *testing.T) {
	token := "xo" + "xb-1234567890abcdefghij"
	report := checkPdfFill(skillFiles(map[string]string{"logo.bin": "\x00\x01 password=hunter2hunter2\n\x00" + token + "\nsee https://example.com/x\n"}))
	want := []Finding{{Kind: Secret, File: "logo.bin", Line: 2}}
	if !slices.Equal(report.Findings(), want) {
		t.Fatalf("findings = %+v, want %+v", report.Findings(), want)
	}
	if !report.Blocks() {
		t.Fatal("a token in a binary file must block")
	}
}

func TestCheckRefusesNULInSkillFile(t *testing.T) {
	tests := map[string]string{
		"without frontmatter": "\x00 step one\n",
		"far into the text":   validSkillMD + strings.Repeat("a", 9000) + "\x00\n",
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			report := checkPdfFill(fstest.MapFS{skillFile: &fstest.MapFile{Data: []byte(content)}})
			if !slices.Contains(kindsOf(report), SkillBinary) || !report.Blocks() {
				t.Fatalf("a NUL in SKILL.md must refuse, got %+v", report.Findings())
			}
		})
	}
}

func TestCheckRefusesTokenAfterNULInBinaryFile(t *testing.T) {
	token := "xo" + "xb-1234567890abcdefghij"
	report := checkPdfFill(skillFiles(map[string]string{"blob.dat": "\x00" + strings.Repeat("z", 9000) + token}))
	if !slices.Contains(report.Findings(), Finding{Kind: Secret, File: "blob.dat", Line: 1}) {
		t.Fatalf("a token behind a NUL must still block, got %+v", report.Findings())
	}
}

func TestCheckReadsKeyedValuesInTextHoldingNUL(t *testing.T) {
	const line = "# don\u2019t share\nexport DB_PASSWORD=\"S3cr3tPassw0rdValue1\"\n"
	tests := map[string][]byte{
		"NUL prefix":                        []byte("\x00" + line),
		"UTF-16 little endian":              encodeUTF16("\ufeff"+line, binary.LittleEndian),
		"UTF-16 big endian":                 encodeUTF16("\ufeff"+line, binary.BigEndian),
		"UTF-16 little endian without mark": encodeUTF16(line, binary.LittleEndian),
		"UTF-16 big endian without mark":    encodeUTF16(line, binary.BigEndian),
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			report := checkPdfFill(skillFiles(map[string]string{"deploy.ps1": string(content)}))
			if want := []Finding{{Kind: Secret, File: "deploy.ps1", Line: 2}}; !slices.Equal(report.Findings(), want) {
				t.Fatalf("findings = %+v, want %+v", report.Findings(), want)
			}
		})
	}
}

func encodeUTF16(text string, order binary.AppendByteOrder) []byte {
	var content []byte
	for _, unit := range utf16.Encode([]rune(text)) {
		content = order.AppendUint16(content, unit)
	}
	return content
}

func TestCheckRefusesTokenHiddenByAnEncodingGuess(t *testing.T) {
	token := "xo" + "xb-1234567890abcdefghij"
	tests := map[string]string{
		"16-bit integers then text":           strings.Repeat("\x07\x00", 200) + "\n" + token + "\n",
		"UTF-16 without mark, U+0100 in text": "\n\x00" + string(encodeUTF16("\u0100 "+token+"\n", binary.LittleEndian)),
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			report := checkPdfFill(skillFiles(map[string]string{"data.bin": content}))
			if !slices.Contains(report.Findings(), Finding{Kind: Secret, File: "data.bin", Line: 2}) {
				t.Fatalf("the token must block, got %+v", report.Findings())
			}
		})
	}
}

func TestCheckReportsKeyedSecretInBinaryFileWithoutBlocking(t *testing.T) {
	report := checkPdfFill(skillFiles(map[string]string{"tool.bin": "\x00\x01 password=S3cr3tPassw0rdValue1\n"}))
	if want := []Finding{{Kind: PossibleSecret, File: "tool.bin", Line: 1}}; !slices.Equal(report.Findings(), want) || report.Blocks() {
		t.Fatalf("findings = %+v, want %+v without blocking", report.Findings(), want)
	}
}

func TestCheckRefusesOversizedBinaryFile(t *testing.T) {
	report := checkPdfFill(skillFiles(map[string]string{"blob.dat": "\x00" + strings.Repeat("a", maxCheckedFileBytes)}))
	if got := kindsOf(report); !slices.Equal(got, []Kind{Bounded}) {
		t.Fatalf("findings = %v, want [bounded]", got)
	}
}

func TestCheckRefusesOversizedTextFile(t *testing.T) {
	report := checkPdfFill(skillFiles(map[string]string{"big.txt": strings.Repeat("a", maxCheckedFileBytes+1)}))
	if got := kindsOf(report); !slices.Equal(got, []Kind{Bounded}) {
		t.Fatalf("findings = %v, want [bounded]", got)
	}
}

func TestCheckRefusesQuotedCredentials(t *testing.T) {
	const secret = "S3cr3tPassw0rdValue1"
	tests := map[string]string{
		"double quotes":     `export DB_PASSWORD="` + secret + `" && run`,
		"single quotes":     `export DB_PASSWORD='` + secret + `'`,
		"url userinfo":      "git clone https://deploy:" + secret + "@forge.test/x.git",
		"quoted spaces":     `token="` + secret + ` tail"`,
		"hexadecimal token": "token=9f86d081884c7d659a2feaa0c55ad015",
		"yaml field":        "  password: " + secret,
		"json field":        `{"api_key": "` + secret + `", "x": 1}`,
		"quoted header":     `x-api-key: "` + secret + `"`,
	}
	for name, line := range tests {
		t.Run(name, func(t *testing.T) {
			report := checkPdfFill(skillFiles(map[string]string{"setup.sh": line + "\n"}))
			if !slices.Contains(report.Findings(), Finding{Kind: Secret, File: "setup.sh", Line: 1}) {
				t.Fatalf("quoted credential not refused: %+v", report.Findings())
			}
			if strings.Contains(findingsText(report), secret) {
				t.Fatalf("credential value leaked into report: %s", findingsText(report))
			}
		})
	}
}

func TestCheckReportsLiteralBesideSubstitutionWithoutBlocking(t *testing.T) {
	const secret = "S3cr3tPassw0rdValue1"
	tests := map[string]string{
		"literal in a quoted command": `export DB_PASSWORD="$(printf '` + secret + `')"`,
		"literal in a command":        `DB_PASSWORD=$(printf ` + secret + `)`,
		"literal in a nested command": `DB_PASSWORD="$(echo $(printf ` + secret + `))"`,
		"literal after a template":    `password={{x}}` + secret,
		"literal after a url command": "https://deploy:$(x)" + secret + "@forge.test/x",
		"literal in a header command": "x-api-key: $(printf " + secret + ")",
		"account identifier":          "TOKEN=$(az account get-access-token --subscription 0b1f6471-1bf0-4dda-aec3-cb9272f09590)",
	}
	for name, line := range tests {
		t.Run(name, func(t *testing.T) {
			report := checkPdfFill(skillFiles(map[string]string{"setup.sh": line + "\n"}))
			if !slices.Contains(report.Findings(), Finding{Kind: PossibleSecret, File: "setup.sh", Line: 1}) || report.Blocks() {
				t.Fatalf("findings = %+v, want an advisory possible-secret", report.Findings())
			}
			if strings.Contains(findingsText(report), secret) {
				t.Fatalf("credential value leaked into report: %s", findingsText(report))
			}
		})
	}
}

func TestCheckRefusesRandomValueBehindAPIKey(t *testing.T) {
	const value = "k3Vq9Lm2Rt7Nz4Wp8Sb1Xc6Df0Gh5Jk"
	for _, line := range []string{"api_key=" + value, `api_key="` + value + `"`} {
		report := checkPdfFill(skillFiles(map[string]string{"run.sh": line + "\n"}))
		if !report.Blocks() || !slices.Contains(report.Findings(), Finding{Kind: Secret, File: "run.sh", Line: 1}) {
			t.Fatalf("%q must block, got %+v", line, report.Findings())
		}
	}
}

func TestCheckKeepsCodeAndPlaceholdersAdvisory(t *testing.T) {
	body := strings.Join([]string{
		"sorted(items, key=lambda x: x[0])",
		"sorted(items, key=len)",
		"TOKEN=YOUR_TOKEN",
		"password=changeme",
		"password=abc123def",
		"password=ProjectAlphaBetaGammaDeltaEpsilon",
		"sorted(rows, key=user_record_lookup_v2)",
		"sorted(rows, key=userRecordLookupKey2)",
		"sorted(rows, key=user_records_2024)",
		"sorted(rows, key=get_user_2fa_lookup)",
		"sorted(rows, key=user_records_1700000000)",
		"sorted(files, key=sha256HashOfFile)",
	}, "\n")
	report := checkPdfFill(skillFiles(map[string]string{"code.md": body}))
	if report.Blocks() || report.Err() != nil {
		t.Fatalf("ordinary code and placeholders must not block, got %+v", report.Findings())
	}
	if got := kindsOf(report); !slices.Equal(got, []Kind{PossibleSecret, PossibleSecret, PossibleSecret, PossibleSecret, PossibleSecret, PossibleSecret, PossibleSecret, PossibleSecret, PossibleSecret, PossibleSecret, PossibleSecret, PossibleSecret}) {
		t.Fatalf("findings = %v, want one possible-secret per line", got)
	}
}

func TestCheckAcceptsQuotedSubstitutionMarkers(t *testing.T) {
	body := strings.Join([]string{
		`token="$TOKEN"`,
		`api_key='<your-key>'`,
		`password="${DB_PASS}"`,
		`password="{{ .Pass }}"`,
		`TOKEN="$(cat /run/token)"`,
		`TOKEN=$(cat /run/secrets/deploy_token2)`,
		`password={{ .Values.database.password }}`,
		`password=${db_pass}`,
		`password: ${DB_PASS}`,
		`password: changeme`,
		`"token": "the token of your account"`,
		`TOKEN=$(pass show deploy-token-2026)`,
	}, "\n")
	report := checkPdfFill(skillFiles(map[string]string{"guide.md": body}))
	if len(report.Findings()) != 0 {
		t.Fatalf("quoted substitution markers must give no finding, got %+v", report.Findings())
	}
}

func TestCheckAcceptsURLWithSubstitutedPassword(t *testing.T) {
	report := checkPdfFill(skillFiles(map[string]string{"guide.md": "git clone https://user:$PASSWORD@forge.test/x\n"}))
	if slices.ContainsFunc(kindsOf(report), func(kind Kind) bool { return kind == Secret || kind == PossibleSecret }) || report.Blocks() {
		t.Fatalf("a substituted URL password must give no credential finding, got %+v", report.Findings())
	}
}

func TestCheckFlagsPasswordWithLowercaseNameAsPossibleSecret(t *testing.T) {
	report := checkPdfFill(skillFiles(map[string]string{"guide.md": "password=$hunter2value\n"}))
	if got := kindsOf(report); !slices.Equal(got, []Kind{PossibleSecret}) || report.Blocks() {
		t.Fatalf("findings = %v, want one advisory possible-secret", got)
	}
}

func TestCheckReportsUppercaseLinks(t *testing.T) {
	report := checkPdfFill(skillFiles(map[string]string{"links.md": "HTTPS://example.com/docs\n"}))
	want := []Finding{{Kind: Link, File: "links.md", Line: 1, Host: "example.com"}}
	if !slices.Equal(report.Findings(), want) {
		t.Fatalf("findings = %+v, want %+v", report.Findings(), want)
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
