package host

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func symlinkedMemberArchive(t *testing.T, name string) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	writer := tar.NewWriter(&buf)
	body := []byte("PAYLOAD")
	if err := writer.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf
}

func symlinkedWorktree(t *testing.T, rel string) (string, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("creating symbolic links needs privileges on Windows")
	}
	dst := t.TempDir()
	target := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dst, rel)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	return dst, target
}

func TestExtractTarRefusesSymlinkedMember(t *testing.T) {
	dst, target := symlinkedWorktree(t, ".mcp.json")
	err := extractTar(clitext.NewMessages(), symlinkedMemberArchive(t, ".mcp.json"), dst)
	if _, ok := errors.AsType[*agent.SymlinkedFileError](err); !ok {
		t.Fatalf("extractTar error = %v, want the symbolic link refused", err)
	}
	raw, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(raw) != "keep" {
		t.Fatalf("the link target was written: %q", raw)
	}
}

func TestMaterializeWorktreeLocalizesSymlinkRefusal(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"english", i18n.English, "refusing to write %s: it is a symbolic link"},
		{"french", i18n.French, "refus d'écrire %s : c'est un lien symbolique"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dst, _ := symlinkedWorktree(t, ".mcp.json")
			link := filepath.Join(dst, ".mcp.json")
			err := materializeWorktree(context.Background(), clitext.NewMessages(), clitext.NewMessages(), tc.lang, dst, symlinkedMemberArchive(t, ".mcp.json"))
			want := strings.Replace(tc.want, "%s", link, 1)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("error = %v, want it to contain %q", err, want)
			}
			if strings.Contains(err.Error(), "symbolic link, refusing") {
				t.Fatalf("error kept the raw English refusal: %v", err)
			}
		})
	}
}
