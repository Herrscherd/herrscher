package vault

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"filippo.io/age/armor"
)

type decryptedExport struct {
	Version int           `json:"version"`
	Entries []exportEntry `json:"entries"`
}

func setTwoEntries(t *testing.T, v *Vault) map[string]string {
	t.Helper()
	values := map[string]string{
		"anthropic-main": sentinel,
		"forge-token":    "gho-export-sentinel-4c1e",
	}
	kinds := map[string]string{"anthropic-main": "api_key", "forge-token": "token"}
	for name, value := range values {
		if err := v.Set(name, kinds[name], value); err != nil {
			t.Fatal(err)
		}
	}
	return values
}

func exportText(v *Vault, dst io.Writer, text string) error {
	recipient, err := ParseExportRecipient(text)
	if err != nil {
		return err
	}
	return v.Export(dst, recipient)
}

func decryptExport(t *testing.T, armored []byte, identity age.Identity) decryptedExport {
	t.Helper()
	plain, err := age.Decrypt(armor.NewReader(bytes.NewReader(armored)), identity)
	if err != nil {
		t.Fatalf("decrypt export: %v", err)
	}
	var got decryptedExport
	if err := json.NewDecoder(plain).Decode(&got); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	return got
}

func TestExportRoundTripsEveryEntryThroughAPostQuantumIdentity(t *testing.T) {
	v, _ := openWritable(t)
	values := setTwoEntries(t, v)
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := v.Export(&out, identity.Recipient()); err != nil {
		t.Fatalf("Export: %v", err)
	}
	if bytes.Contains(out.Bytes(), []byte(sentinel)) {
		t.Fatal("the export holds a secret in clear text")
	}
	got := decryptExport(t, out.Bytes(), identity)
	if got.Version != ExportVersion {
		t.Fatalf("export version = %d, want %d", got.Version, ExportVersion)
	}
	if len(got.Entries) != len(values) {
		t.Fatalf("export holds %d entries, want %d", len(got.Entries), len(values))
	}
	for _, entry := range got.Entries {
		want, known := values[entry.Name]
		if !known {
			t.Fatalf("export holds unknown entry %q", entry.Name)
		}
		if entry.Value != want {
			t.Fatalf("entry %s decrypts to %q, want its stored value", entry.Name, entry.Value)
		}
		if entry.Type == "" || entry.UpdatedAt.IsZero() {
			t.Fatalf("entry %s lost its type or write time: %+v", entry.Name, entry)
		}
	}
}

func TestExportOfAFreshVaultHoldsNoEntry(t *testing.T) {
	v, _ := openWritable(t)
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := v.Export(&out, identity.Recipient()); err != nil {
		t.Fatal(err)
	}
	if got := decryptExport(t, out.Bytes(), identity); len(got.Entries) != 0 {
		t.Fatalf("export of a fresh vault holds %d entries", len(got.Entries))
	}
}

func TestExportRefusesAClassicRecipient(t *testing.T) {
	v, _ := openWritable(t)
	setTwoEntries(t, v)
	var out bytes.Buffer
	err := exportText(v, &out, classicRecipient)
	if !errors.Is(err, ErrNotPostQuantum) {
		t.Fatalf("Export to a classic X25519 recipient: %v, want ErrNotPostQuantum", err)
	}
	if out.Len() != 0 {
		t.Fatalf("a refused export wrote %d bytes", out.Len())
	}
	if !strings.Contains(err.Error(), "age-keygen -pq") {
		t.Fatalf("refusal %q does not say to use age-keygen -pq", err)
	}
}

const classicRecipient = "age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p"

func TestExportRefusesAnSSHRecipient(t *testing.T) {
	v, _ := openWritable(t)
	setTwoEntries(t, v)
	var out bytes.Buffer
	err := exportText(v, &out, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAINP0xL9tnLmsZ+jf/Gn+g4iPKcSZINXpdSREFHrbY1IW")
	if !errors.Is(err, ErrNotPostQuantum) {
		t.Fatalf("Export to an SSH recipient: %v, want ErrNotPostQuantum", err)
	}
}

func TestExportRefusesAMalformedPostQuantumRecipient(t *testing.T) {
	v, _ := openWritable(t)
	setTwoEntries(t, v)
	var out bytes.Buffer
	err := exportText(v, &out, "age1pq1notakey")
	if !errors.Is(err, ErrBadRecipient) {
		t.Fatalf("Export to a malformed recipient: %v, want ErrBadRecipient", err)
	}
}

func TestExportNeverWritesTheVaultKey(t *testing.T) {
	v, dir := openWritable(t)
	setTwoEntries(t, v)
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err = v.Export(&out, identity.Recipient()); err != nil {
		t.Fatal(err)
	}
	key, err := readKey(filepath.Join(dir, keyFileName))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := age.Decrypt(armor.NewReader(bytes.NewReader(out.Bytes())), identity)
	if err != nil {
		t.Fatalf("decrypt export: %v", err)
	}
	cleartext, err := io.ReadAll(plain)
	if err != nil {
		t.Fatalf("read decrypted export: %v", err)
	}
	forms := map[string][]byte{
		"raw":    key,
		"hex":    []byte(hex.EncodeToString(key)),
		"base64": []byte(base64.StdEncoding.EncodeToString(key)),
	}
	for form, encoded := range forms {
		if bytes.Contains(cleartext, encoded) {
			t.Fatalf("the decrypted export holds the vault key in %s form", form)
		}
	}
}

func TestParseExportRecipientAcceptsAnUppercaseKey(t *testing.T) {
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseExportRecipient(strings.ToUpper(identity.Recipient().String())); err != nil {
		t.Fatalf("uppercase post-quantum recipient: %v", err)
	}
}

func TestParseExportRecipientRefusesMixedCase(t *testing.T) {
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	text := identity.Recipient().String()
	mixed := strings.ToUpper(text[:1]) + text[1:]
	if _, err := ParseExportRecipient(mixed); !errors.Is(err, ErrBadRecipient) {
		t.Fatalf("mixed-case recipient: %v, want ErrBadRecipient", err)
	}
}

func TestParseExportRecipientRefusesAnUppercaseClassicKey(t *testing.T) {
	if _, err := ParseExportRecipient(strings.ToUpper(classicRecipient)); !errors.Is(err, ErrNotPostQuantum) {
		t.Fatalf("uppercase classic recipient: %v, want ErrNotPostQuantum", err)
	}
}
