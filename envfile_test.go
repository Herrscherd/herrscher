package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "herrscher.env")
	content := "# a comment\n" +
		"\n" +
		"HERRSCHER_TEST_TOKEN=abc.def-ghi\n" +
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
		"HERRSCHER_TEST_TOKEN", "HERRSCHER_TEST_EXPORTED", "HERRSCHER_TEST_TABEXPORT", "HERRSCHER_TEST_QUOTED",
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
	if err := loadEnvFile(testMessages(), path, testLang()); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"HERRSCHER_TEST_TOKEN":     "abc.def-ghi",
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
	if err := loadEnvFile(testMessages(), path, testLang()); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("HERRSCHER_TEST_PRESET"); got != "fromenv" {
		t.Errorf("real env should win over the file, got %q", got)
	}
}

func TestLoadEnvFileRefusesAMissingFile(t *testing.T) {
	err := loadEnvFile(testMessages(), filepath.Join(t.TempDir(), "absent.env"), testLang())
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a named env file that is missing must fail, got %v", err)
	}
}

func TestLoadOptionalEnvFileMissingIsOK(t *testing.T) {
	if err := loadOptionalEnvFile(testMessages(), filepath.Join(t.TempDir(), "absent.env"), testLang()); err != nil {
		t.Errorf("the implicit env file may be missing, got %v", err)
	}
}

func TestLoadHostEnvRefusesAnExplicitEnvFileThatIsMissing(t *testing.T) {
	t.Setenv(implicitEnvFileVar, "")
	t.Setenv(envFileVar, filepath.Join(t.TempDir(), "absent.env"))
	if err := os.Unsetenv(implicitEnvFileVar); err != nil {
		t.Fatal(err)
	}
	if err := loadHostEnv(testMessages()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("an explicit HERRSCHER_ENV_FILE that is missing must stop the start, got %v", err)
	}
}

func TestLoadHostEnvKeepsTheImplicitEnvFileOptionalInAChildProcess(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv(envFileVar, "")
	t.Setenv(implicitEnvFileVar, "")
	if err := loadHostEnv(testMessages()); err != nil {
		t.Fatalf("a missing implicit ./.env must not stop the start, got %v", err)
	}
	if os.Getenv(implicitEnvFileVar) == "" {
		t.Fatal("the implicit env file must be marked so a child process keeps it optional")
	}
	if err := loadHostEnv(testMessages()); err != nil {
		t.Fatalf("a child process inheriting the implicit ./.env must not fail on it, got %v", err)
	}
}
