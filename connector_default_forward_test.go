package main

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/host"
)

func TestTheTerminalDefaultIsForwardedToTheDaemon(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the command socket is a named pipe on windows")
	}
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	t.Setenv("BUCKET_SECRET", "s3cr3t")
	instance := uniqueDefaultInstance()
	t.Setenv("HERRSCHER_INSTANCE_ID", instance)
	layout := testRuntime(t)
	received := serveDefaultForward(t, layout, instance)
	fake := connectorstest.New(t, "drive")

	args := []string{"bucket", "--kind", "keyed", "--region", "eu", "--secret-env", "BUCKET_SECRET", "--default"}
	if err := runConnectorAdd(t.Context(), layout, testMessages(), host.NewMessages(), fake.Connector(), args); err != nil {
		t.Fatalf("drive add with --default: %v", err)
	}
	if got, want := <-received, []string{"connection", "default", "drive:bucket"}; !slices.Equal(got, want) {
		t.Fatalf("the daemon received %v, want %v", got, want)
	}
}

func TestAFailedTerminalDefaultNamesTheRemedy(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	t.Setenv("BUCKET_SECRET", "s3cr3t")
	t.Setenv("HERRSCHER_INSTANCE_ID", uniqueDefaultInstance())
	layout := testRuntime(t)
	fake := connectorstest.New(t, "drive")
	args := []string{"bucket", "--kind", "keyed", "--region", "eu", "--secret-env", "BUCKET_SECRET", "--default"}

	err := runConnectorAdd(t.Context(), layout, testMessages(), host.NewMessages(), fake.Connector(), args)
	if err == nil || !strings.Contains(err.Error(), "drive:bucket") || !strings.Contains(err.Error(), "herrscher connection default drive:bucket") {
		t.Fatalf("runConnectorAdd = %v, want an error naming the connection and the connection default command", err)
	}

	t.Setenv("HERRSCHER_LANG", "fr")
	err = runConnectorAdd(t.Context(), layout, testMessages(), host.NewMessages(), fake.Connector(), []string{"other", "--kind", "keyed", "--region", "eu", "--secret-env", "BUCKET_SECRET", "--default"})
	if err == nil || !strings.Contains(err.Error(), "lancez") || !strings.Contains(err.Error(), "herrscher connection default drive:other") {
		t.Fatalf("french runConnectorAdd = %v, want the french remedy", err)
	}
}

func uniqueDefaultInstance() string {
	return "dfl" + strconv.FormatInt(time.Now().UnixNano()%1e9, 36)
}

func serveDefaultForward(t *testing.T, layout host.RuntimeLayout, instance string) <-chan []string {
	t.Helper()
	path := host.CommandSocketPathIn(layout, instance)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() {
		if err := ln.Close(); err != nil {
			t.Error(err)
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Error(err)
		}
	})
	received := make(chan []string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		line, err := bufio.NewReader(conn).ReadBytes('\n')
		if err != nil {
			t.Error(err)
			return
		}
		var req protocol.CommandRequest
		if err := json.Unmarshal(line, &req); err != nil {
			t.Error(err)
			return
		}
		received <- req.Argv
		payload, err := json.Marshal(protocol.CommandResponse{Protocol: protocol.Version, Ok: new(string)})
		if err != nil {
			t.Error(err)
			return
		}
		if _, err := conn.Write(append(payload, '\n')); err != nil {
			t.Error(err)
		}
	}()
	return received
}
