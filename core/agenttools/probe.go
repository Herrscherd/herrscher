package agenttools

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/localized"
)

const probeWait = 10 * time.Second

var errServerSilent = localized.NewSentinel(clitext.HostFaultSelfToolsSilent, "herrscher mcp answered, but listed no tool")

func serverEnv(socket string) []string {
	return append(gitenv.Environ(), envx.CommandSocketVar+"="+socket)
}

// CountServed starts the herrscher MCP server on the daemon at socket and counts the tools it lists.
func CountServed(ctx context.Context, socket string) (int, error) {
	binary := agent.SelfBin()
	if binary == "" {
		return 0, errServerSilent
	}
	bounded, cancel := context.WithTimeout(ctx, probeWait)
	defer cancel()
	command := exec.CommandContext(bounded, binary, "mcp")
	command.Env = serverEnv(socket)
	command.Stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}` + "\n")
	out, err := command.Output()
	if err != nil {
		return 0, err
	}
	return listedTools(out)
}

func listedTools(out []byte) (int, error) {
	for _, line := range bytes.Split(out, []byte("\n")) {
		var reply struct {
			ID     int `json:"id"`
			Result struct {
				Tools []json.RawMessage `json:"tools"`
			} `json:"result"`
		}
		if json.Unmarshal(line, &reply) == nil && reply.ID == 2 && len(reply.Result.Tools) > 0 {
			return len(reply.Result.Tools), nil
		}
	}
	return 0, errServerSilent
}
