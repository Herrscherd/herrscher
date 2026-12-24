package host

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

type failingDispatcher struct{}

func (failingDispatcher) Dispatch(context.Context, []string) (string, error) {
	return "", errors.New("no such session")
}

func answerOverPipe(t *testing.T, request string) cmdResponse {
	t.Helper()
	client, server := net.Pipe()
	t.Cleanup(func() { obs.LogCleanup(client.Close()) })
	go handleCommandConn(context.Background(), server, failingDispatcher{}, defaultCommandReadTimeout)
	if _, err := client.Write([]byte(request + "\n")); err != nil {
		t.Fatalf("write request: %v", err)
	}
	line, err := bufio.NewReader(client).ReadBytes('\n')
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	var resp cmdResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		t.Fatalf("decode response %q: %v", line, err)
	}
	return resp
}

func TestCommandResponsesCarryTheProtocolVersionAndAStableCode(t *testing.T) {
	malformed := answerOverPipe(t, `{"argv":[]}`)
	if malformed.Protocol != protocol.Version || malformed.Code != protocol.ErrorMalformedRequest || malformed.Err == nil {
		t.Fatalf("malformed request response = %+v, want protocol %d and code %q", malformed, protocol.Version, protocol.ErrorMalformedRequest)
	}
	failed := answerOverPipe(t, `{"argv":["session","show"]}`)
	if failed.Protocol != protocol.Version || failed.Code != protocol.ErrorCommandFailed || failed.Err == nil || *failed.Err != "no such session" {
		t.Fatalf("failed command response = %+v, want protocol %d, code %q and the text", failed, protocol.Version, protocol.ErrorCommandFailed)
	}
}

func TestDispatchLiveCommandRefusesADaemonOfAnotherProtocolVersion(t *testing.T) {
	answers := map[string]string{
		"without a protocol field":       `{"ok":"from another daemon"}`,
		"another version's session list": `{"protocol":1,"ok":"[{\"Name\":\"lead\",\"ContextTokens\":4200}]"}`,
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			path := daemonAnsweringOnce(t, answer)
			out, handled, err := dispatchLiveCommand(context.Background(), clitext.NewMessages(), isolatedRuntimeDir(t), path, []string{"session", "list"})
			if !handled || !errors.Is(err, errProtocolMismatch) || out != "" {
				t.Fatalf("dispatchLiveCommand against %s = output %q, handled %v, err %v; want no output and errProtocolMismatch", name, out, handled, err)
			}
		})
	}
}

func daemonAnsweringOnce(t *testing.T, answer string) string {
	t.Helper()
	layout := testRuntime(t)
	path := CommandSocketPathIn(layout, fmt.Sprintf("protocol-test-%d-%d", os.Getpid(), time.Now().UnixNano()))
	ln, err := listenCommandSocket(t.Context(), clitext.NewMessages(), layout, path)
	if err != nil {
		t.Fatalf("listenCommandSocket: %v", err)
	}
	t.Cleanup(func() {
		obs.LogCleanup(ln.Close())
		obs.LogCleanup(os.Remove(path))
	})
	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer func() { obs.LogCleanup(conn.Close()) }()
		if _, readErr := bufio.NewReader(conn).ReadBytes('\n'); readErr != nil {
			return
		}
		obs.LogCleanup(writeLine(conn, answer))
	}()
	return path
}

func writeLine(conn net.Conn, line string) error {
	_, err := conn.Write([]byte(line + "\n"))
	return err
}

func TestCommandSocketAnswersAnEmptyLineWithMalformedRequest(t *testing.T) {
	resp := answerOverPipe(t, "")
	if resp.Protocol != protocol.Version || resp.Code != protocol.ErrorMalformedRequest || resp.Err == nil {
		t.Fatalf("empty line response = %+v, want protocol %d and code %q", resp, protocol.Version, protocol.ErrorMalformedRequest)
	}
}

func TestUnencodableCommandResponseBecomesACommandFailure(t *testing.T) {
	var resp protocol.CommandResponse
	if err := json.Unmarshal(encodeCommandResponse(cmdResponse{Protocol: protocol.Version, Code: "boom"}), &resp); err != nil {
		t.Fatalf("the fallback line does not decode: %v", err)
	}
	if resp.Protocol != protocol.Version || resp.Code != protocol.ErrorCommandFailed || resp.Err == nil {
		t.Fatalf("fallback response = %+v, want protocol %d, code %q and an error text", resp, protocol.Version, protocol.ErrorCommandFailed)
	}
}
