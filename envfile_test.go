package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/host"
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
	outsideAnySession(t)
	unsetForTest(t, implicitEnvFileVar)
	t.Setenv(host.EnvFileVar, filepath.Join(t.TempDir(), "absent.env"))
	if err := loadHostEnv(testMessages()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("an explicit HERRSCHER_ENV_FILE that is missing must stop the start, got %v", err)
	}
}

func TestLoadHostEnvRefusesAMissingEnvFileWhoseImplicitMarkerNamesAnotherPath(t *testing.T) {
	outsideAnySession(t)
	dir := t.TempDir()
	t.Setenv(implicitEnvFileVar, filepath.Join(dir, ".env"))
	t.Setenv(host.EnvFileVar, filepath.Join(dir, "absent.env"))
	if err := loadHostEnv(testMessages()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a marker left by another env file must not make a missing explicit one optional, got %v", err)
	}
}

func TestLoadHostEnvKeepsTheImplicitEnvFileOptionalInAChildProcess(t *testing.T) {
	outsideAnySession(t)
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv(host.EnvFileVar, "")
	t.Setenv(implicitEnvFileVar, "")
	if err := loadHostEnv(testMessages()); err != nil {
		t.Fatalf("a missing implicit ./.env must not stop the start, got %v", err)
	}
	want, err := filepath.Abs(".env")
	if err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(implicitEnvFileVar); got != want {
		t.Fatalf("implicit marker = %q, want the absolute path %q of the implicit env file", got, want)
	}
	if got := os.Getenv(host.EnvFileVar); got != want {
		t.Fatalf("%s = %q, want the absolute path %q", host.EnvFileVar, got, want)
	}
	t.Chdir(t.TempDir())
	if err := loadHostEnv(testMessages()); err != nil {
		t.Fatalf("a child process inheriting the implicit ./.env must not fail on it, got %v", err)
	}
}

func TestLoadHostEnvLetsAProcessSpawnedForASessionStartWithoutItsEnvFile(t *testing.T) {
	for _, variable := range []string{host.SessionVar, host.SessionCommandSocketVar} {
		t.Run(variable, func(t *testing.T) {
			outsideAnySession(t)
			unsetForTest(t, implicitEnvFileVar)
			t.Setenv(variable, "set-by-the-daemon")
			t.Setenv(host.EnvFileVar, filepath.Join(t.TempDir(), "absent.env"))
			if err := loadHostEnv(testMessages()); err != nil {
				t.Fatalf("a bridge, mcp or hook process must not die on a missing inherited env file, got %v", err)
			}
		})
	}
}

func outsideAnySession(t *testing.T) {
	t.Helper()
	unsetForTest(t, host.SessionVar)
	unsetForTest(t, host.SessionCommandSocketVar)
}

func unsetForTest(t *testing.T, variable string) {
	t.Helper()
	t.Setenv(variable, "")
	if err := os.Unsetenv(variable); err != nil {
		t.Fatal(err)
	}
}

func TestLoadHostEnvTreatsAnUnmarkedOrLegacyMarkedDefaultEnvFileAsImplicit(t *testing.T) {
	for _, marker := range []string{"", legacyImplicitMarker} {
		outsideAnySession(t)
		t.Chdir(t.TempDir())
		defaultPath, err := filepath.Abs(defaultEnvFile)
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv(host.EnvFileVar, defaultPath)
		t.Setenv(implicitEnvFileVar, marker)
		if err := loadHostEnv(testMessages()); err != nil {
			t.Fatalf("marker %q: a missing %s left by an older host must stay optional, got %v", marker, defaultPath, err)
		}
		if got := os.Getenv(implicitEnvFileVar); got != defaultPath {
			t.Fatalf("marker %q: implicit marker = %q, want it rewritten to %q", marker, got, defaultPath)
		}
	}
}

func TestLoadHostEnvKeepsAnUnmarkedEnvFileOutsideTheWorkingDirectoryExplicit(t *testing.T) {
	outsideAnySession(t)
	t.Chdir(t.TempDir())
	t.Setenv(host.EnvFileVar, filepath.Join(t.TempDir(), defaultEnvFile))
	t.Setenv(implicitEnvFileVar, legacyImplicitMarker)
	if err := loadHostEnv(testMessages()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a missing env file that is not the working directory .env must stop the start, got %v", err)
	}
}
