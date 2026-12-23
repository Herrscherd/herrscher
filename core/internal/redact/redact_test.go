package redact

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestOutputMasksSecrets(t *testing.T) {
	registerSecretShapes(t, "zqtk_", "zqpat_")
	cases := []struct {
		name       string
		in         string
		wantAbsent string
		wantKeep   string
	}{
		{"url userinfo", "fatal: unable to access https://alice:s3cr3t@forge.example.test/x.git", "s3cr3t", "forge.example.test"},
		{"plugin token form", "error: bad credentials zqtk_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", "zqtk_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", "bad credentials"},
		{"plugin fine-grained form", "token zqpat_11ABCDEFG0abcdefghijklmnop rejected", "zqpat_11ABCDEFG0abcdefghijklmnop", "rejected"},
		{"bearer header", "Authorization: Bearer eyJhbGciOi.foo.bar", "eyJhbGciOi.foo.bar", "Bearer"},
		{"password field", "url?token=abc123&password=hunter2 nope", "hunter2", "nope"},
		{"api_key query", "GET https://h.test/v1?api_key=XYZ123&a=1 failed", "XYZ123", "failed"},
		{"apikey query, any case", "url ?APIKEY=ZZZ9 failed", "ZZZ9", "failed"},
		{"key query", "https://h.test/x?key=KKK99 bad", "KKK99", "bad"},
		{"env variable", "ORCHARD_API_KEY=sk-live-ABC123 rejected", "sk-live-ABC123", "ORCHARD_API_KEY="},
		{"snake case key", "x_api_key=ZZ1 rejected", "ZZ1", "rejected"},
		{"x-api-key header", "request headers: X-Api-Key: HDR123 refused", "HDR123", "refused"},
		{"basic authorization header", "Authorization: Basic dXNlcjpzM2NyZXQ=\nrefused", "dXNlcjpzM2NyZXQ=", "refused"},
		{"authorization header without scheme", "authorization: tok_Q7xZ\nrefused", "tok_Q7xZ", "refused"},
		{"negotiate authorization header", "Authorization: Negotiate YWJjZGVmZ2g=\nrefused", "YWJjZGVmZ2g=", "refused"},
		{"ntlm authorization header", "Authorization: NTLM TlRMTVNTUAABAAAA\nrefused", "TlRMTVNTUAABAAAA", "refused"},
		{"aws4 authorization header", "Authorization: AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20260101/us-east-1/s3/aws4_request, Signature=abcdef0123\nrefused", "AKIDEXAMPLE", "refused"},
		{"proxy authorization header", "Proxy-Authorization: Basic cHJveHk=\nrefused", "cHJveHk=", "refused"},
		{"git trace send header", "=> Send header: Authorization: NTLM TlRMTVNTUAABAAAA\nrefused", "TlRMTVNTUAABAAAA", "refused"},
		{"timestamped git trace curl header", "12:00:00.000000 http.c:123 => Send header: Authorization: Basic dXNlcjpzM2NyZXQ=\nrefused", "dXNlcjpzM2NyZXQ=", "refused"},
		{"authorization mid-sentence in git error", "error: request: authorization: tok_Q7xZ refused", "tok_Q7xZ", "error: request:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Output([]byte(c.in))
			if strings.Contains(got, c.wantAbsent) {
				t.Fatalf("secret leaked: %q still contains %q", got, c.wantAbsent)
			}
			if !strings.Contains(got, mask) {
				t.Fatalf("expected a %q marker in %q", mask, got)
			}
			if c.wantKeep != "" && !strings.Contains(got, c.wantKeep) {
				t.Fatalf("diagnostic context %q lost from %q", c.wantKeep, got)
			}
		})
	}
}

func TestAuthorizationSchemeStaysVisibleWhileItsCredentialIsMasked(t *testing.T) {
	const in = "Authorization: Negotiate YWJjZGVmZ2g=\nrefused"
	if got, want := Output([]byte(in)), "Authorization: Negotiate REDACTED\nrefused"; got != want {
		t.Fatalf("Output(%q) = %q, want %q", in, got, want)
	}
}

func TestOutputReadsAuthorizationOnlyAsAHeaderLine(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			"phrase mid-sentence is masked to the end of its line",
			"the forge replied authorization: denied by policy, retry later",
			"the forge replied authorization: REDACTED",
		},
		{
			"a bare name followed by a line break does not swallow the next line",
			"authorization:\nfatal: x",
			"authorization:\nfatal: x",
		},
		{
			"a header line at the start of a line masks its value to the end of that line only",
			"authorization: denied by policy\nfatal: x",
			"authorization: REDACTED\nfatal: x",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Output([]byte(c.in)); got != c.want {
				t.Fatalf("Output(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestOutputMasksTheSecretShapesAPluginDeclares(t *testing.T) {
	registerSecretShapes(t, "zq_")
	got := Output([]byte("upstream rejected zq_ABCDEFGHIJKLMNOP1234 today"))
	if strings.Contains(got, "zq_ABCDEFGHIJKLMNOP1234") || !strings.Contains(got, mask) {
		t.Fatalf("declared shape not masked: %q", got)
	}
}

func TestOutputKeepsPluginShapeNoPluginDeclares(t *testing.T) {
	registerSecretShapes(t)
	got := Output([]byte("upstream rejected zqtk_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 today"))
	if got != "upstream rejected zqtk_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 today" {
		t.Fatalf("undeclared plugin shape altered: %q", got)
	}
}

func TestOutputKeepsWordsWhoseTailLooksLikeAShape(t *testing.T) {
	const line = "branch risk-management-review-2026 is ready"
	if got := Output([]byte(line)); got != line {
		t.Fatalf("word altered by the shape matcher: %q", got)
	}
}

func TestShapeRegexpIsCompiledOncePerDeclaredSet(t *testing.T) {
	first := ShapeRegexps()
	if !sameMatchers(ShapeRegexps(), first) {
		t.Fatal("ShapeRegexps recompiled although the declared shapes did not change")
	}
	registerSecretShapes(t, "zq_")
	second := ShapeRegexps()
	if sameMatchers(second, first) {
		t.Fatal("ShapeRegexps kept the matchers of the previous declared set")
	}
	if !sameMatchers(ShapeRegexps(), second) {
		t.Fatal("ShapeRegexps recompiled again without a change")
	}
}

func sameMatchers(a, b []*regexp.Regexp) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestOutputMasksEveryBuiltinShapeWithoutAnyPlugin(t *testing.T) {
	registerSecretShapes(t)
	for _, token := range []string{
		"xoxb-1234567890abcdefghij",
		"xoxp-1234567890abcdefghij",
		"sk-live-ABCDEFGHIJKLMNOPQRST",
		"AKIAIOSFODNN7EXAMPLE",
		"glpat-abcdefghijklmnopqrst",
	} {
		t.Run(token, func(t *testing.T) {
			got := Output([]byte("rejected " + token + " today"))
			if strings.Contains(got, token) {
				t.Fatalf("built-in shape not masked: %q", got)
			}
		})
	}
}

func TestOutputLeavesNamesThatOnlyEndInKey(t *testing.T) {
	got := Output([]byte("monkey=banana turkey=dinde"))
	if got != "monkey=banana turkey=dinde" {
		t.Fatalf("unrelated pairs altered: %q", got)
	}
}

func TestOutputTrimsAndPreservesPlainText(t *testing.T) {
	got := Output([]byte("  merge conflict in main.go\n"))
	if got != "merge conflict in main.go" {
		t.Fatalf("plain text altered: %q", got)
	}
}

func TestOutputCapsLength(t *testing.T) {
	got := Output([]byte(strings.Repeat("x", maxOutputRunes+500)))
	if !strings.HasSuffix(got, "… (truncated)") {
		t.Fatalf("expected truncation marker, got tail %q", got[len(got)-20:])
	}
	if n := len([]rune(got)); n > maxOutputRunes+len([]rune("… (truncated)")) {
		t.Fatalf("output not capped: %d runes", n)
	}
}

func TestOutputMasksSecretsAfterAnyJoiner(t *testing.T) {
	registerSecretShapes(t)
	cases := []struct {
		name   string
		in     string
		secret string
	}{
		{"underscore before an AWS key", "APIKEY_AKIAIOSFODNN7EXAMPLE", "AKIAIOSFODNN7EXAMPLE"},
		{"underscore before an Orchard key", "KEY_sk-live-ABCDEFGHIJKLMNOPQRST", "sk-live-ABCDEFGHIJKLMNOPQRST"},
		{"letter before a chat token", "tokenxoxb-1234567890abcdefghij", "xoxb-1234567890abcdefghij"},
		{"digit before a forge token", "v2glpat-abcdefghijklmnopqrst", "glpat-abcdefghijklmnopqrst"},
		{"equal sign before an Orchard key", "x=sk-live-ABCDEFGHIJKLMNOPQRST", "sk-live-ABCDEFGHIJKLMNOPQRST"},
		{"colon before an Orchard key", "host:sk-live-ABCDEFGHIJKLMNOPQRST", "sk-live-ABCDEFGHIJKLMNOPQRST"},
		{"double quote before an Orchard key", `"sk-live-ABCDEFGHIJKLMNOPQRST"`, "sk-live-ABCDEFGHIJKLMNOPQRST"},
		{"slash before an Orchard key", "path/sk-live-ABCDEFGHIJKLMNOPQRST", "sk-live-ABCDEFGHIJKLMNOPQRST"},
		{"hyphen before an Orchard key", "old-sk-live-ABCDEFGHIJKLMNOPQRST", "sk-live-ABCDEFGHIJKLMNOPQRST"},
		{"parenthesis before an Orchard key", "(sk-live-ABCDEFGHIJKLMNOPQRST)", "sk-live-ABCDEFGHIJKLMNOPQRST"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Output([]byte("rejected " + c.in + " today"))
			if strings.Contains(got, c.secret) {
				t.Fatalf("secret leaked after its joiner: %q", got)
			}
		})
	}
}

func TestOutputKeepsWordsEndingInAShapePrefix(t *testing.T) {
	registerSecretShapes(t)
	for _, line := range []string{
		"risk-management-review-2026 is ready",
		"desk-top-review-2026 is ready",
	} {
		if got := Output([]byte(line)); got != line {
			t.Fatalf("word altered by the shape matcher: %q", got)
		}
	}
}

func TestOutputMasksShortShapesGluedToAWordWhenTheBodyHasAnUppercase(t *testing.T) {
	registerSecretShapes(t)
	cases := []struct {
		name   string
		in     string
		secret string
	}{
		{"short prefix glued to a letter", "xsk-live-ABCDEFGHIJKLMNOPQRST", "sk-live-ABCDEFGHIJKLMNOPQRST"},
		{"short prefix glued to a word", "tokensk-live-ABCDEFGHIJKLMNOPQRST", "sk-live-ABCDEFGHIJKLMNOPQRST"},
		{"realistic project key glued to a word", "tokensk-proj-Xk3vQ9mL2pR7nT4wZ8sB", "proj-Xk3vQ9mL2pR7nT4wZ8sB"},
		{"uppercase only in the last character", "xsk-live-abcdefghijklmnopqrstU", "live-abcdefghijklmnopqrstU"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Output([]byte("rejected " + c.in + " today"))
			if strings.Contains(got, c.secret) {
				t.Fatalf("short shape glued to a word leaked: %q", got)
			}
		})
	}
}

func TestOutputKeepsShortGluedPrefixWithoutAnUppercaseOrALongEnoughBody(t *testing.T) {
	registerSecretShapes(t)
	for _, line := range []string{
		"xsk-live-abcdefghijklmnopqrst is ready",
		"xsk-abcdefghijklmnopqrst is ready",
		"tasksk-Oops is ready",
		"risk-management-review-2026 is ready",
		"xsk-management-review-2026 is ready",
	} {
		if got := Output([]byte(line)); got != line {
			t.Fatalf("word altered by the shape matcher: %q", got)
		}
	}
}

func TestOutputMasksShortShapesGluedToAWordWhenTheBodyHasADigit(t *testing.T) {
	registerSecretShapes(t, "zq_")
	cases := []struct {
		name   string
		in     string
		secret string
	}{
		{"short prefix glued to a letter", "xsk-abcdef1234567890abcd", "abcdef1234567890abcd"},
		{"short prefix glued to a hex key", "xsk-0123456789abcdef0123456789abcdef", "0123456789abcdef0123456789abcdef"},
		{"digit before a short prefix", "1sk-abcdef1234567890abcd", "abcdef1234567890abcd"},
		{"plugin short prefix glued to a letter", "xzq_abcdef1234567890abcd", "abcdef1234567890abcd"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Output([]byte("rejected " + c.in + " today"))
			if strings.Contains(got, c.secret) {
				t.Fatalf("short shape glued to a word leaked: %q", got)
			}
		})
	}
}

func TestOutputDoesNotReadABearerTokenAcrossALineBreak(t *testing.T) {
	out := Output([]byte("Bearer\nabc.def-ghi"))
	if out != "Bearer\nabc.def-ghi" {
		t.Fatalf("Output = %q, want the token on the next line left alone", out)
	}
}

func TestCredentialsReturnOnlyTheCredentialWithItsClass(t *testing.T) {
	token := "xo" + "xb-1234567890abcdefghij"
	got := Credentials([]byte("password=hunter2 and " + token + " and https://alice:s3cr3t@forge.test/x"))
	want := []Credential{
		{Class: URLUserinfo, Value: "alice:s3cr3t"},
		{Class: KeyedValue, Value: "hunter2"},
		{Class: ShapedToken, Value: token},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Credentials() = %+v, want %+v", got, want)
	}
}

func TestCredentialsReadQuotedValuesWithoutTheirQuotes(t *testing.T) {
	cases := map[string]string{
		`export DB_PASSWORD="S3cr3t value" && run`: "S3cr3t value",
		`token='abc123def456'`:                     "abc123def456",
		`api_key="unclosed value`:                  "unclosed value",
	}
	for in, want := range cases {
		got := Credentials([]byte(in))
		if len(got) != 1 || got[0].Value != want {
			t.Fatalf("Credentials(%q) = %+v, want the value %q alone", in, got, want)
		}
	}
}

func TestCredentialsReadFieldsThatMaskLeavesReadable(t *testing.T) {
	cases := map[string]string{
		`password: S3cr3tValue`:       "S3cr3tValue",
		`{"api_key": "abc def", "x"}`: "abc def",
	}
	for in, want := range cases {
		got := Credentials([]byte(in))
		if len(got) != 1 || got[0] != (Credential{Value: want, Class: FieldValue}) {
			t.Fatalf("Credentials(%q) = %+v, want the field value %q alone", in, got, want)
		}
		if masked := Output([]byte(in)); masked != in {
			t.Fatalf("Output(%q) = %q, want it unchanged", in, masked)
		}
	}
}

func TestOutputMasksQuotedValuesAndKeepsTheRestReadable(t *testing.T) {
	cases := map[string]string{
		`export DB_PASSWORD="S3cr3t" && run tests`: `export DB_PASSWORD=REDACTED && run tests`,
		`export DB_PASSWORD='S3cr3t' ; next`:       `export DB_PASSWORD=REDACTED ; next`,
		`token="S3cr3t value" failed here`:         `token=REDACTED failed here`,
		`x-api-key: HDR123 refused`:                `x-api-key: REDACTED refused`,
		`x-api-key: $(printf S3cr3t) refused`:      `x-api-key: REDACTED refused`,
		`token=$(printf S3cr3t) failed`:            `token=REDACTED failed`,
		`token={{ .Token }} failed`:                `token=REDACTED failed`,
	}
	for in, want := range cases {
		if got := Output([]byte(in)); got != want {
			t.Fatalf("Output(%q) = %q, want %q", in, got, want)
		}
	}
}
