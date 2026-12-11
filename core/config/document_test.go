package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestADocumentEditIsReadBackByLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	doc, err := ReadDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"compactAt": "70", "telemetry.enabled": "false", "cmd": "banyan --verbose", PluginWritesKey: "ask"} {
		if setErr := doc.Set(key, value); setErr != nil {
			t.Fatalf("Set(%s): %v", key, setErr)
		}
	}
	if _, err = doc.Write(path); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CompactAt == nil || *cfg.CompactAt != 70 || !cfg.TelemetryOff() || cfg.Cmd != "banyan --verbose" || cfg.PluginWrites() != "ask" {
		t.Fatalf("Load = %+v, want the four edits", cfg)
	}
	if got, getErr := doc.Get(PluginWritesKey); getErr != nil || !strings.Contains(got, "ask") {
		t.Fatalf("Get(%s) = %q, %v, want ask", PluginWritesKey, got, getErr)
	}

	reread, err := ReadDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = reread.Unset("telemetry.enabled"); err != nil {
		t.Fatal(err)
	}
	if _, err = reread.Write(path); err != nil {
		t.Fatal(err)
	}
	if cfg, err = Load(path); err != nil || cfg.TelemetryOff() {
		t.Fatalf("after unset Load = %+v, %v, want telemetry back to its default", cfg, err)
	}
}

func TestAWriteTheDaemonWouldRefuseLeavesTheFileAsItWas(t *testing.T) {
	cases := map[string][2]string{
		"an unknown key":          {"compactAtt", "70"},
		"a value of another type": {"compactAt", `"seventy"`},
		"a refused value":         {"compactAt", "250"},
	}
	for name, edit := range cases {
		path := filepath.Join(t.TempDir(), "config.json")
		const before = "{\n  \"cmd\": \"banyan\"\n}\n"
		if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
			t.Fatal(err)
		}
		doc, err := ReadDocument(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := doc.Set(edit[0], edit[1]); err != nil {
			t.Fatalf("%s: Set: %v", name, err)
		}
		if _, err := doc.Write(path); err == nil {
			t.Errorf("%s: Write accepted what Load refuses", name)
		}
		if after, readErr := os.ReadFile(path); readErr != nil || string(after) != before {
			t.Errorf("%s: file = %q, %v, want it untouched", name, after, readErr)
		}
	}
}

func TestAKeyTheFileAlreadyHeldDoesNotBlockAnEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"$schema": "https://example.invalid/config.json", "cmd": "banyan"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := ReadDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = doc.Set("compactAt", "60"); err != nil {
		t.Fatal(err)
	}
	if _, err = doc.Write(path); err != nil {
		t.Fatalf("Write refused an edit because of a key Load ignores: %v", err)
	}
}

func TestARewriteKeepsTheCommentedFileBesideIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(Template("", ":8787")), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := ReadDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = doc.Set("language", "fr"); err != nil {
		t.Fatal(err)
	}
	backup, err := doc.Write(path)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := os.ReadFile(backup)
	if err != nil || !strings.Contains(string(kept), "//") {
		t.Fatalf("backup %q = %q, %v, want the commented original", backup, kept, err)
	}
}

func TestAKeyThatCrossesAValueOrMissesIsNamed(t *testing.T) {
	doc := Document{root: map[string]any{"cmd": "banyan"}}
	if err := doc.Set("cmd.inner", "x"); !errors.Is(err, ErrNotAnObject) {
		t.Errorf("Set across a string: %v, want ErrNotAnObject", err)
	}
	if err := doc.Unset("telemetry.enabled"); !errors.Is(err, ErrNoSuchKey) {
		t.Errorf("Unset of an absent key: %v, want ErrNoSuchKey", err)
	}
	if _, err := doc.Get("a..b"); !errors.Is(err, ErrEmptyKey) {
		t.Errorf("Get of an empty segment: %v, want ErrEmptyKey", err)
	}
}

func TestWriteReplacesTheFilePrivatelyPastAStrayStagingName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	doc, err := ReadDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = doc.Set("cmd", "banyan --verbose"); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(path+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err = doc.Write(path); err != nil {
		t.Fatalf("Write blocked by a stray staging name: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat config: %v", err)
	}
	if info.Mode().Perm() != documentMode {
		t.Fatalf("config mode = %v; want %v", info.Mode().Perm(), documentMode)
	}
	if cfg, err := Load(path); err != nil || cfg.Cmd != "banyan --verbose" {
		t.Fatalf("Load = %+v, %v; want the edit", cfg, err)
	}
}

func TestConfigSetRefusesAPluginWritesTypoThatLoadStillReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	doc, err := ReadDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Set(PluginWritesKey, "alow"); err != nil {
		t.Fatal(err)
	}
	if _, err := doc.Write(path); !errors.Is(err, ErrPluginWrites) || !strings.Contains(err.Error(), `"alow"`) {
		t.Fatalf("Write with alow = %v, want ErrPluginWrites naming the value", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the refused value was written: %v", err)
	}
	if err := os.WriteFile(path, []byte(`{"approvals": {"pluginWrites": "alow"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if cfg, err := Load(path); err != nil || cfg.PluginWrites() != "ask" || len(cfg.Ignored) != 1 || cfg.Ignored[0].Value != "alow" {
		t.Fatalf("Load of alow = %+v, %v, want it read as ask and listed", cfg, err)
	}
}

func TestAPluginWritesTypoInTheFileBlocksOnlyAnEditOfThatKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"approvals": {"pluginWrites": "alow"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	edit := func(key, value string) error {
		doc, err := ReadDocument(path)
		if err != nil {
			t.Fatal(err)
		}
		if setErr := doc.Set(key, value); setErr != nil {
			t.Fatal(setErr)
		}
		_, err = doc.Write(path)
		return err
	}
	if err := edit("compactAt", "70"); err != nil {
		t.Fatalf("set compactAt beside a plugin writes typo = %v, want it written", err)
	}
	for key, value := range map[string]string{PluginWritesKey: "a low", " " + PluginWritesKey + " ": "a low", "approvals": `{"pluginWrites": "a low"}`} {
		if err := edit(key, value); !errors.Is(err, ErrPluginWrites) || !strings.Contains(err.Error(), `"a low"`) {
			t.Fatalf("set %s to %s = %v, want ErrPluginWrites naming the quoted value", key, value, err)
		}
	}
}
