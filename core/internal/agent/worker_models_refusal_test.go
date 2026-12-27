package agent_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func refusedWorkerModelsCause(t *testing.T, seed func(t *testing.T, home string)) error {
	t.Helper()
	store := agent.NewStore(t.TempDir())
	created, err := store.Create(agent.CreateSpec{Name: "scripter", Backend: "cedar"})
	if err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	seed(t, created.Home)
	got, ok := store.Get("scripter")
	if !ok || got.WorkerModelsErr == nil {
		t.Fatal("a broken worker-models must be refused")
	}
	return got.WorkerModelsErr
}

func seedWorkerModelsDirectory(t *testing.T, home string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(home, "worker-models"), 0o755); err != nil {
		t.Fatalf("make worker-models directory: %v", err)
	}
}

func seedWorkerModelsDanglingLink(t *testing.T, home string) {
	t.Helper()
	target := filepath.Join(t.TempDir(), "absent")
	if err := os.Symlink(target, filepath.Join(home, "worker-models")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symbolic link creation is not permitted in this Windows session: %v", err)
		}
		t.Fatalf("make dangling worker-models link: %v", err)
	}
}

func TestUnreadableWorkerModelsCauseIsLocalizedAndCarriesNoOSText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent", "worker-models")
	cases := []struct {
		name, en, fr string
		cause        func(t *testing.T) error
	}{
		{
			name: "permission",
			cause: func(*testing.T) error {
				return &agent.WorkerModelsError{Path: path, Err: &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}}
			},
			en: "worker-models of agent scripter cannot be read: permission denied",
			fr: "worker-models de l'agent scripter ne se lit pas : permission refusée",
		},
		{
			name: "directory",
			cause: func(t *testing.T) error {
				t.Helper()
				return refusedWorkerModelsCause(t, seedWorkerModelsDirectory)
			},
			en: "worker-models of agent scripter cannot be read: it is a directory",
			fr: "worker-models de l'agent scripter ne se lit pas : c'est un répertoire",
		},
		{
			name: "dangling link",
			cause: func(t *testing.T) error {
				t.Helper()
				return refusedWorkerModelsCause(t, seedWorkerModelsDanglingLink)
			},
			en: "worker-models of agent scripter cannot be read: its link points to nothing",
			fr: "worker-models de l'agent scripter ne se lit pas : son lien ne mène à rien",
		},
		{
			name: "generic",
			cause: func(*testing.T) error {
				return &agent.WorkerModelsError{Path: path, Err: &fs.PathError{Op: "read", Path: path, Err: syscall.EIO}}
			},
			en: "worker-models of agent scripter cannot be read",
			fr: "worker-models de l'agent scripter ne se lit pas",
		},
		{
			name: "unknown reason without an OS error",
			cause: func(*testing.T) error {
				return &agent.WorkerModelsError{Path: path, Line: 2, Reason: agent.WorkerModelsReason("unknown")}
			},
			en: "worker-models of agent scripter cannot be read",
			fr: "worker-models de l'agent scripter ne se lit pas",
		},
		{
			name: "untyped cause carrying OS text",
			cause: func(*testing.T) error {
				return &fs.PathError{Op: "read", Path: path, Err: syscall.EIO}
			},
			en: "worker-models of agent scripter cannot be read",
			fr: "worker-models de l'agent scripter ne se lit pas",
		},
	}
	messages := clitext.NewMessages()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			refusal := &agent.RolesRefusedError{Agent: "scripter", Cause: tc.cause(t)}
			english := refusal.Phrase(messages, i18n.English)
			if english != tc.en {
				t.Fatalf("cause in English = %q, want %q", english, tc.en)
			}
			french := refusal.Phrase(messages, i18n.French)
			if french != tc.fr {
				t.Fatalf("cause in French = %q, want %q", french, tc.fr)
			}
			for _, text := range []string{english, french} {
				if strings.Contains(text, path) || strings.Contains(text, "input/output error") {
					t.Fatalf("cause carries OS text or the path: %q", text)
				}
			}
		})
	}
}
