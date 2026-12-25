//go:build !windows

package daemonsocket_test

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

const ownerOnly os.FileMode = 0o600

func TestASocketIsNeverVisibleToOthers(t *testing.T) {
	layout := runtimetest.Layout(t)
	path := layout.Socket("cmd")
	relaxed := make(chan os.FileMode, 1)
	stop, watching := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(watching)
		watchMode(path, relaxed, stop)
	}()
	listener, err := daemonsocket.Listen(t.Context(), layout, path)
	close(stop)
	<-watching
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { obs.LogCleanup(listener.Close()) })
	if len(relaxed) != 0 {
		t.Fatalf("the socket was visible with mode %o", <-relaxed)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != ownerOnly {
		t.Fatalf("socket mode = %o, want %o", info.Mode().Perm(), ownerOnly)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("the directory holds %v, want the socket alone", entries)
	}
}

func watchMode(path string, relaxed chan<- os.FileMode, stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		default:
		}
		if info, err := os.Lstat(path); err == nil && info.Mode().Perm() != ownerOnly {
			relaxed <- info.Mode().Perm()
			return
		}
	}
}

func TestASocketAnotherDaemonServesIsTaken(t *testing.T) {
	layout := runtimetest.Layout(t)
	free, taken := layout.Socket("free"), layout.Socket("taken")
	daemontest.Handle(t, taken, func(net.Conn) {})
	for name, claim := range map[string]func() error{
		"EnsureFree": func() error { return daemonsocket.EnsureFree(t.Context(), layout, free, taken) },
		"Listen": func() error {
			_, err := daemonsocket.Listen(t.Context(), layout, taken)
			return err
		},
	} {
		if refusal, ok := errors.AsType[*daemonsocket.TakenError](claim()); !ok || refusal.Path != taken {
			t.Errorf("%s did not refuse the socket another daemon serves: %v", name, refusal)
		}
	}
	if _, err := daemonlink.Dial(t.Context(), layout, taken); err != nil {
		t.Fatalf("the socket of the other daemon no longer answers: %v", err)
	}
}

func TestEnsureFreeLeavesADeadSocketInPlace(t *testing.T) {
	layout := runtimetest.Layout(t)
	path := layout.Socket("dead")
	daemontest.Dead(t, path)
	if err := daemonsocket.EnsureFree(t.Context(), layout, path); err != nil {
		t.Fatalf("EnsureFree on a dead socket = %v, want nil", err)
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("the dead socket is gone: %v", err)
	}
}

func TestListenReplacesADeadSocket(t *testing.T) {
	layout := runtimetest.Layout(t)
	path := layout.Socket("dead")
	daemontest.Dead(t, path)
	daemontest.Serve(t, layout, path, &daemontest.Recorder{Out: "alive"})
	if out, err := daemonlink.Dispatch(t.Context(), layout, path, []string{"status"}); err != nil || out != "alive" {
		t.Fatalf("Dispatch = %q, %v, want the new daemon", out, err)
	}
}

func TestReleasingASocketLeavesTheOneANewerDaemonBound(t *testing.T) {
	layout, path, serving, stop := opened(t, &daemonsocket.Server{Commands: &daemontest.Recorder{Out: "old"}, JoinBudget: time.Second, OnOverrun: func(time.Duration) {}})
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	daemontest.Serve(t, layout, path, &daemontest.Recorder{Out: "new"})
	stop()
	ended(t, serving.Released, "the release of the older socket")
	if out, err := daemonlink.Dispatch(context.Background(), layout, path, []string{"status"}); err != nil || out != "new" {
		t.Fatalf("Dispatch = %q, %v, want the newer daemon", out, err)
	}
}

func TestRemoveFilesRemovesSocketsAlone(t *testing.T) {
	layout := runtimetest.Layout(t)
	socket, regular := layout.Socket("cmd"), layout.Socket("notes")
	daemontest.Dead(t, socket)
	if err := os.WriteFile(regular, nil, ownerOnly); err != nil {
		t.Fatal(err)
	}
	if err := daemonsocket.RemoveFiles(layout.Socket("absent"), socket, regular); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(socket); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the socket is still there: %v", err)
	}
	if _, err := os.Lstat(regular); err != nil {
		t.Fatalf("the regular file was removed: %v", err)
	}
}
