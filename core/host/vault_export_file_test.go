package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"filippo.io/age"
	"filippo.io/age/armor"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault"
)

const classicRecipient = "age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p"

const forgeTokenSentinel = "gho-export-sentinel-4c1e"

type exportedEntry struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type exportedVault struct {
	Version int             `json:"version"`
	Entries []exportedEntry `json:"entries"`
}

func inProcessForward(t *testing.T) func(context.Context, []string) (string, bool, error) {
	t.Helper()
	return func(ctx context.Context, argv []string) (string, bool, error) {
		recipient := ""
		for index := 0; index+1 < len(argv); index++ {
			if argv[index] == "--"+VaultParamTo {
				recipient = argv[index+1]
			}
		}
		reply, err := runExportVerb(ctx, recipient)
		return reply, true, err
	}
}

func runExportVerb(ctx context.Context, recipient string) (string, error) {
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountVaultFamily(reg, clitext.NewMessages(), func() i18n.Language { return i18n.English }, secretSource{in: strings.NewReader(""), prompt: io.Discard}); err != nil {
		return "", err
	}
	result, err := reg.Run(ctx, []string{nsVault, VaultVerbExport}, contracts.Input{Args: map[string]string{VaultParamTo: recipient}})
	if err != nil {
		return "", err
	}
	text, ok := result.Data().(string)
	if !ok {
		return "", errors.New("vault export replied with no armored text")
	}
	return text, nil
}

func exportOutFile(t *testing.T, forward func(context.Context, []string) (string, bool, error), recipient, out string) (string, bool, error) {
	t.Helper()
	input, err := ParseVaultExport(clitext.NewMessages(), []string{"--to", recipient, "--out", out})
	if err != nil {
		t.Fatal(err)
	}
	return ExportVaultFile(t.Context(), clitext.NewMessages(), i18n.English, forward, input)
}

func setExportEntries(t *testing.T) map[string]string {
	t.Helper()
	if _, err := runVaultVerb(t, verbSentinel, "set", map[string]string{paramName: "arbor-main"}); err != nil {
		t.Fatal(err)
	}
	if _, err := runVaultVerb(t, forgeTokenSentinel, "set", map[string]string{paramName: "forge-token", paramVaultType: "token"}); err != nil {
		t.Fatal(err)
	}
	return map[string]string{"arbor-main": verbSentinel, "forge-token": forgeTokenSentinel}
}

func decryptFileExport(t *testing.T, path string, identity age.Identity) exportedVault {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := age.Decrypt(armor.NewReader(bytes.NewReader(data)), identity)
	if err != nil {
		t.Fatalf("decrypt the written file: %v", err)
	}
	var got exportedVault
	if err := json.NewDecoder(plain).Decode(&got); err != nil {
		t.Fatalf("decode the written file: %v", err)
	}
	return got
}

func TestVaultExportWritesAnArmoredFileOnlyOnce(t *testing.T) {
	useVaultState(t)
	values := setExportEntries(t)
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "backup.age")
	reply, handled, err := exportOutFile(t, inProcessForward(t), identity.Recipient().String(), out)
	if err != nil || !handled {
		t.Fatalf("vault export --out: handled %v, %v", handled, err)
	}
	if !strings.Contains(reply, out) {
		t.Fatalf("reply %q does not name the file written", reply)
	}
	info, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != fs.FileMode(0o600) {
		t.Fatalf("export file mode = %v, want 0600", info.Mode().Perm())
	}
	got := decryptFileExport(t, out, identity)
	if len(got.Entries) != len(values) {
		t.Fatalf("file holds %d entries, want %d", len(got.Entries), len(values))
	}
	for _, entry := range got.Entries {
		if values[entry.Name] != entry.Value {
			t.Fatalf("entry %s reads back as %q, want its stored value", entry.Name, entry.Value)
		}
	}
	before, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, secondErr := exportOutFile(t, inProcessForward(t), identity.Recipient().String(), out); !errors.Is(secondErr, vault.ErrExportExists) {
		t.Fatalf("second export over the file: %v, want ErrExportExists", secondErr)
	}
	after, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("a refused export changed the file that exists")
	}
}

func TestVaultExportRefusesAClassicRecipientBeforeTheFile(t *testing.T) {
	useVaultState(t)
	setExportEntries(t)
	out := filepath.Join(t.TempDir(), "backup.age")
	if err := os.WriteFile(out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	asked := func(context.Context, []string) (string, bool, error) {
		t.Fatal("the daemon was asked for an export the client refused")
		return "", false, nil
	}
	_, handled, err := exportOutFile(t, asked, classicRecipient, out)
	if !handled || !errors.Is(err, vault.ErrNotPostQuantum) {
		t.Fatalf("export to a classic recipient over an existing file: handled %v, %v, want ErrNotPostQuantum", handled, err)
	}
	if data, readErr := os.ReadFile(out); readErr != nil || string(data) != "keep" {
		t.Fatalf("the existing file changed: %q, %v", data, readErr)
	}
}

func TestVaultExportRefusesAnExistingFileBeforeAskingTheDaemon(t *testing.T) {
	useVaultState(t)
	setExportEntries(t)
	out := filepath.Join(t.TempDir(), "backup.age")
	if err := os.WriteFile(out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	asked := func(context.Context, []string) (string, bool, error) {
		t.Fatal("the daemon was asked for an export over an existing file")
		return "", false, nil
	}
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := exportOutFile(t, asked, identity.Recipient().String(), out); !errors.Is(err, vault.ErrExportExists) {
		t.Fatalf("export over an existing file: %v, want ErrExportExists", err)
	}
}

func TestVaultExportRefusesASymlinkAtThePath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need a privilege on Windows")
	}
	useVaultState(t)
	setExportEntries(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "backup.age")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := exportOutFile(t, inProcessForward(t), identity.Recipient().String(), link); !errors.Is(err, vault.ErrExportExists) {
		t.Fatalf("export through a symbolic link: %v, want ErrExportExists", err)
	}
	if _, err := os.Stat(target); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the export followed the link and wrote its target: %v", err)
	}
}

func TestCreateExportFileNeverOverwrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup.age")
	if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := createExportFile(path); !errors.Is(err, vault.ErrExportExists) {
		t.Fatalf("createExportFile over an existing file: %v, want ErrExportExists", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "keep" {
		t.Fatalf("createExportFile changed the existing file: %q, %v", data, err)
	}
}

func TestVaultExportWithoutADaemonWritesNothing(t *testing.T) {
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "backup.age")
	absent := func(context.Context, []string) (string, bool, error) { return "", false, nil }
	reply, handled, err := exportOutFile(t, absent, identity.Recipient().String(), out)
	if handled || err != nil || reply != "" {
		t.Fatalf("export without a daemon: (%q, %v, %v), want not handled, no reply and no error", reply, handled, err)
	}
	if _, statErr := os.Lstat(out); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("export without a daemon left %s behind: %v", out, statErr)
	}
}

func TestExportVaultFileWithoutOutIsLeftToTheDaemon(t *testing.T) {
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	input, err := ParseVaultExport(clitext.NewMessages(), []string{"--to", identity.Recipient().String()})
	if err != nil {
		t.Fatal(err)
	}
	_, handled, err := ExportVaultFile(t.Context(), clitext.NewMessages(), i18n.English, inProcessForward(t), input)
	if handled || err != nil {
		t.Fatalf("handled %v, %v; want not handled and no error", handled, err)
	}
}

func TestExportVaultFileRefusesEmptyOutWithoutForwardingIt(t *testing.T) {
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	var forwarded [][]string
	forward := func(_ context.Context, argv []string) (string, bool, error) {
		forwarded = append(forwarded, argv)
		return "", true, nil
	}
	_, _, err = exportOutFile(t, forward, identity.Recipient().String(), "")
	if !errors.Is(err, vault.ErrExportWrite) {
		t.Fatalf("empty --out: %v, want the write error", err)
	}
	if len(forwarded) != 0 {
		t.Fatalf("empty --out reached the daemon: %v", forwarded)
	}
}

func TestExportVaultFileNeverForwardsOut(t *testing.T) {
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "backup.age")
	var forwarded []string
	forward := func(_ context.Context, argv []string) (string, bool, error) {
		forwarded = argv
		return "armored", true, nil
	}
	if _, _, err := exportOutFile(t, forward, identity.Recipient().String(), out); err != nil {
		t.Fatal(err)
	}
	for _, arg := range forwarded {
		if arg == "--"+VaultParamOut || arg == "--"+VaultParamOut+"="+out {
			t.Fatalf("--out reached the daemon: %v", forwarded)
		}
	}
}

func TestDaemonRefusesExportOutWithoutWritingFile(t *testing.T) {
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "backup.age")
	reg := cli.NewRegistry(clitext.NewMessages())
	if mountErr := mountVaultFamily(reg, clitext.NewMessages(), func() i18n.Language { return i18n.English }, secretSource{in: strings.NewReader(""), prompt: io.Discard}); mountErr != nil {
		t.Fatal(mountErr)
	}
	_, err = reg.Run(t.Context(), []string{nsVault, VaultVerbExport}, contracts.Input{Args: map[string]string{VaultParamTo: identity.Recipient().String(), VaultParamOut: out}})
	if !errors.Is(err, errVaultExportOut) {
		t.Fatalf("daemon export with --out = %v, want errVaultExportOut", err)
	}
	if _, statErr := os.Lstat(out); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("daemon wrote %s: %v", out, statErr)
	}
}
