package daemonlink

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

func TestADialTimeoutOnAnAbsentSocketReportsNoDaemon(t *testing.T) {
	if err := dialError(t.Context(), os.ErrDeadlineExceeded, runtimetest.SocketPath(t, "absent.sock")); !IsNotRunning(err) {
		t.Fatalf("dialError = %v, want no daemon running", err)
	}
}

func TestCancellationOrPrefersTheContextError(t *testing.T) {
	broken := errors.New("write: broken pipe")
	ctx, cancel := context.WithCancel(t.Context())
	if got := cancellationOr(ctx, broken); !errors.Is(got, broken) {
		t.Fatalf("live context: got %v, want the transport error", got)
	}
	cancel()
	if got := cancellationOr(ctx, broken); !errors.Is(got, context.Canceled) {
		t.Fatalf("cancelled context: got %v, want context.Canceled", got)
	}
}

func TestMissing(t *testing.T) {
	cases := map[string]struct {
		prepare func(t *testing.T, path string)
		want    bool
	}{
		"absent path": {prepare: func(*testing.T, string) {}, want: true},
		"dangling symbolic link": {prepare: func(t *testing.T, path string) {
			t.Helper()
			if err := os.Symlink("target.sock", path); err != nil {
				t.Skipf("symbolic links unavailable: %v", err)
			}
		}},
		"present file": {prepare: func(t *testing.T, path string) {
			t.Helper()
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			path := runtimetest.SocketPath(t, "probe.sock")
			tc.prepare(t, path)
			if got := missing(path); got != tc.want {
				t.Fatalf("missing(%q) = %v, want %v", path, got, tc.want)
			}
		})
	}
}

func TestASocketInAnAbsentDirectoryIsMissing(t *testing.T) {
	if path := filepath.Join(runtimetest.Root(t), "gone", "absent.sock"); !missing(path) {
		t.Fatalf("missing(%q) = false, want true when its directory does not exist", path)
	}
}

func TestASocketInADirectoryThatCannotBeListedIsNotMissing(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions are not enforced here")
	}
	dir := filepath.Join(runtimetest.Root(t), "searchonly")
	if err := os.Mkdir(dir, 0o311); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Error(err)
		}
	})
	if path := filepath.Join(dir, "absent.sock"); missing(path) {
		t.Fatalf("missing(%q) = true, want false when its directory cannot be opened", path)
	}
}
