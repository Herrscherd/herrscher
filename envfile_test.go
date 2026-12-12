package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "herrscher.env")
	content := "# a comment\n" +
		"\n" +
		"HERRSCHER_TEST_LABEL=abc.def-ghi\n" +
		"export HERRSCHER_TEST_EXPORTED=fromfile\n" +
		"export\tHERRSCHER_TEST_TABEXPORT=tabbed\n" +
		`HERRSCHER_TEST_QUOTED="a b c"` + "\n" +
		"HERRSCHER_TEST_EQUALS=k=v=w\n" +
		"   HERRSCHER_TEST_SPACED   =  trimmed  \n" +
		"#HERRSCHER_TEST_COMMENTED=nope\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{
		"HERRSCHER_TEST_LABEL", "HERRSCHER_TEST_EXPORTED", "HERRSCHER_TEST_TABEXPORT", "HERRSCHER_TEST_QUOTED",
		"HERRSCHER_TEST_EQUALS", "HERRSCHER_TEST_SPACED", "HERRSCHER_TEST_COMMENTED",
	} {
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Unsetenv(k); err != nil {
				t.Errorf("unset %s: %v", k, err)
			}
		})
	}
	if err := loadEnvFile(t.Context(), testMessages(), path, testLang()); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"HERRSCHER_TEST_LABEL":     "abc.def-ghi",
		"HERRSCHER_TEST_EXPORTED":  "fromfile",
		"HERRSCHER_TEST_TABEXPORT": "tabbed",
		"HERRSCHER_TEST_QUOTED":    "a b c",
		"HERRSCHER_TEST_EQUALS":    "k=v=w",
		"HERRSCHER_TEST_SPACED":    "trimmed",
		"HERRSCHER_TEST_COMMENTED": "",
	}
	for k, want := range cases {
		if got := os.Getenv(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}

func TestLoadEnvFileRespectsExistingEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "herrscher.env")
	if err := os.WriteFile(path, []byte("HERRSCHER_TEST_PRESET=fromfile\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERRSCHER_TEST_PRESET", "fromenv")
	if err := loadEnvFile(t.Context(), testMessages(), path, testLang()); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("HERRSCHER_TEST_PRESET"); got != "fromenv" {
		t.Errorf("real env should win over the file, got %q", got)
	}
}

func TestLoadEnvFileMissingIsOK(t *testing.T) {
	if err := loadEnvFile(t.Context(), testMessages(), filepath.Join(t.TempDir(), "absent.env"), testLang()); err != nil {
		t.Errorf("missing env file should be a no-op, got %v", err)
	}
}

func isolateHostEnv(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv(envFileVar, "")
}

func TestLoadHostEnvExportsTheImplicitEnvFileAsAbsolutePath(t *testing.T) {
	isolateHostEnv(t)
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, ".env"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(project)

	if err := loadHostEnv(testMessages()); err != nil {
		t.Fatal(err)
	}
	if got, want := os.Getenv(envFileVar), filepath.Join(project, ".env"); got != want {
		t.Fatalf("%s = %q, want the absolute implicit file %q", envFileVar, got, want)
	}
}

func TestLoadHostEnvExportsNothingWithoutAnImplicitEnvFile(t *testing.T) {
	isolateHostEnv(t)
	t.Chdir(t.TempDir())

	if err := loadHostEnv(testMessages()); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(envFileVar); got != "" {
		t.Fatalf("%s = %q, want unset when no .env was loaded", envFileVar, got)
	}
}

func TestLoadHostEnvReturnsTheErrorOfTheExplicitFile(t *testing.T) {
	isolateHostEnv(t)
	t.Setenv(envFileVar, t.TempDir())

	if err := loadHostEnv(testMessages()); err == nil {
		t.Fatal("loadHostEnv() = nil, want the read error of the explicit file")
	}
}

func TestLoadHostEnvKeepsTheExplicitVariableOverTheImplicitFile(t *testing.T) {
	isolateHostEnv(t)
	explicit := filepath.Join(t.TempDir(), "daemon.env")
	if err := os.WriteFile(explicit, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, ".env"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(project)
	t.Setenv(envFileVar, explicit)

	if err := loadHostEnv(testMessages()); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(envFileVar); got != explicit {
		t.Fatalf("%s = %q, want the explicit file %q kept", envFileVar, got, explicit)
	}
}

func TestAdoptEnvFileExportsTheAbsolutePathOfTheFile(t *testing.T) {
	isolateHostEnv(t)
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, "daemon.env"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(project)

	if err := adoptEnvFile(t.Context(), testMessages(), "daemon.env", testLang()); err != nil {
		t.Fatal(err)
	}
	if got, want := os.Getenv(envFileVar), filepath.Join(project, "daemon.env"); got != want {
		t.Fatalf("%s = %q, want the absolute adopted file %q", envFileVar, got, want)
	}
}
