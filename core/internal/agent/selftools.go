package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

const (
	mcpVerbArg     = "mcp"
	stdioTransport = "stdio"
	mcpCommandKey  = "command"
)

// SelfToolsServer is the name of the MCP server that gives a session its own daemon's verbs.
const SelfToolsServer = "herrscher"

// ErrTrackedConfig reports a session configuration file that the repository tracks, which the self tools leave untouched.
var ErrTrackedConfig = errors.New("the repository tracks this file, so herrscher leaves it as it is")

func selfToolsEnv() []string {
	return []string{
		"HERRSCHER_COMMAND_SOCKET",
		"HERRSCHER_SESSION",
		"HERRSCHER_SESSION_TOKEN",
		"HERRSCHER_ENV_FILE",
		"HERRSCHER_INSTANCE_ID",
		"HERRSCHER_STATE_DIR",
		"XDG_RUNTIME_DIR",
		"XDG_CONFIG_HOME",
		"LANG",
		"HERRSCHER_SELF_TOOLS_EXPOSE",
		"HOME",
		"PATH",
	}
}

// SelfToolsCallWait is how long one self tool call may last: long enough for the operator to answer the question a refused verb becomes.
const SelfToolsCallWait = HookWait + selfToolsLongestVerb

const selfToolsLongestVerb = 20 * time.Minute

// ErrSymlinkConfig reports a session configuration path that crosses a symbolic link, which the self tools never write through.
var ErrSymlinkConfig = errors.New("the path crosses a symbolic link, so herrscher does not write through it")

var errNotOurServer = errors.New("the herrscher MCP server declared here is not the one herrscher wrote, so it is not enabled")

// MaterializeSelfTools declares the herrscher MCP server in a session worktree,
// for Claude Code (.mcp.json, enabled in .claude/settings.local.json) and Codex
// (.codex/config.toml). A file the repository tracks is left alone, and the
// returned error names it with ErrTrackedConfig.
func MaterializeSelfTools(ctx context.Context, worktree, herrscherBin string) error {
	if herrscherBin == "" {
		return nil
	}
	if err := EnsureGitExcludes(ctx, worktree); err != nil {
		return err
	}
	return withHome(worktree, func(home homeFS) error {
		return errors.Join(
			materializeClaudeSelfTools(ctx, home, herrscherBin),
			materializeCodexSelfTools(ctx, home, herrscherBin),
			materializeCursorSelfTools(ctx, home, herrscherBin),
		)
	})
}

func refuseUnsafe(ctx context.Context, home homeFS, rels ...string) error {
	for _, rel := range rels {
		_, linked, err := home.symlinkedComponent(rel)
		if err != nil {
			return err
		}
		if linked {
			return fmt.Errorf("%s: %w", rel, ErrSymlinkConfig)
		}
		if tracked(ctx, home.root.Name(), rel) {
			return fmt.Errorf("%s: %w", rel, ErrTrackedConfig)
		}
	}
	return nil
}

func materializeCursorSelfTools(ctx context.Context, home homeFS, herrscherBin string) error {
	if err := refuseUnsafe(ctx, home, cursorMCPFile); err != nil {
		return err
	}
	return writeClaudeSelfTools(home, cursorMCPFile, herrscherBin)
}

func materializeClaudeSelfTools(ctx context.Context, home homeFS, herrscherBin string) error {
	declaration, settings := claudeMCPFile, filepath.Join(".claude", localSettingsFile)
	if err := refuseUnsafe(ctx, home, declaration, settings); err != nil {
		return err
	}
	if err := writeClaudeSelfTools(home, declaration, herrscherBin); err != nil {
		return err
	}
	ours, err := declaresOurServer(home, declaration, herrscherBin)
	if err != nil {
		return err
	}
	if !ours {
		return fmt.Errorf("%s: %w", declaration, errNotOurServer)
	}
	return enableClaudeSelfTools(home, settings)
}

func materializeCodexSelfTools(ctx context.Context, home homeFS, herrscherBin string) error {
	if err := refuseUnsafe(ctx, home, codexMCPFile); err != nil {
		return err
	}
	return writeCodexSelfTools(home, codexMCPFile, herrscherBin)
}

func claudeServerEntry(herrscherBin string) map[string]any {
	return map[string]any{
		"type":        stdioTransport,
		mcpCommandKey: herrscherBin,
		"args":        []any{mcpVerbArg},
	}
}

func declaresOurServer(home homeFS, rel, herrscherBin string) (bool, error) {
	doc, err := readJSONDoc(home, rel)
	if err != nil {
		return false, err
	}
	servers, err := objectAt(doc, "mcpServers", "mcpServers")
	if err != nil {
		return false, err
	}
	entry, ok := servers[SelfToolsServer].(map[string]any)
	if !ok {
		return false, nil
	}
	want := claudeServerEntry(herrscherBin)
	args, argsOK := entry["args"].([]any)
	return entry[mcpCommandKey] == want[mcpCommandKey] && entry["type"] == want["type"] && argsOK && len(args) == 1 && args[0] == mcpVerbArg && len(entry) == len(want), nil
}

func tracked(ctx context.Context, worktree, rel string) bool {
	err := gitenv.Command(ctx, "-C", worktree, "ls-files", "--error-unmatch", "--", rel).Run()
	return err == nil
}

func readOrEmpty(home homeFS, rel, empty string) ([]byte, error) {
	buf, err := home.read(rel)
	switch {
	case err == nil && strings.TrimSpace(string(buf)) != "":
		return buf, nil
	case err == nil || os.IsNotExist(err):
		return []byte(empty), nil
	}
	return nil, fmt.Errorf("read %s: %w", rel, err)
}

func writeProviderJSON(home homeFS, rel string, doc map[string]any) error {
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", rel, err)
	}
	if err := writeSelfToolsFile(home, rel, append(out, '\n')); err != nil {
		return fmt.Errorf("write %s: %w", rel, err)
	}
	return nil
}

func writeSelfToolsFile(home homeFS, rel string, content []byte) error {
	recorded, err := readFootprints(home)
	if err != nil {
		return err
	}
	current, err := home.read(rel)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return writeFootprinted(home, rel, content, nil)
	case err != nil:
		return fmt.Errorf("read %s: %w", rel, err)
	}
	_, validated := recorded.Validated[rel]
	_, pending := recorded.Pending[rel]
	if !validated && !pending {
		return writeOwnerOnly(home, rel, content)
	}
	hash := footprintOf(current)
	if recorded.Validated[rel] == hash || recorded.pendingMatches(rel, hash) {
		return writeFootprinted(home, rel, content, nil)
	}
	return &HandEditedError{Path: rel}
}

func writeJSONDoc(home homeFS, rel string, doc map[string]any) error {
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", rel, err)
	}
	if err := home.write(rel, append(out, '\n'), fileMode); err != nil {
		return fmt.Errorf("write %s: %w", rel, err)
	}
	return nil
}

func readJSONDoc(home homeFS, rel string) (map[string]any, error) {
	buf, err := readOrEmpty(home, rel, "{}")
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := json.Unmarshal(buf, &doc); err != nil {
		return nil, fmt.Errorf("parse %s: %w", rel, err)
	}
	if doc == nil {
		doc = make(map[string]any)
	}
	return doc, nil
}

func objectAt(doc map[string]any, key, path string) (map[string]any, error) {
	raw, ok := doc[key]
	if !ok || raw == nil {
		return make(map[string]any), nil
	}
	object, isObject := raw.(map[string]any)
	if !isObject {
		return nil, &SettingsShapeError{Path: path, Want: "an object", Got: raw}
	}
	return object, nil
}

func writeClaudeSelfTools(home homeFS, rel, herrscherBin string) error {
	doc, err := readJSONDoc(home, rel)
	if err != nil {
		return err
	}
	servers, err := objectAt(doc, "mcpServers", "mcpServers")
	if err != nil {
		return err
	}
	servers[SelfToolsServer] = claudeServerEntry(herrscherBin)
	doc["mcpServers"] = servers
	return writeProviderJSON(home, rel, doc)
}

func enableClaudeSelfTools(home homeFS, rel string) error {
	doc, err := readJSONDoc(home, rel)
	if err != nil {
		return err
	}
	var enabled []any
	if raw, ok := doc["enabledMcpjsonServers"]; ok && raw != nil {
		list, isList := raw.([]any)
		if !isList {
			return &SettingsShapeError{Path: "enabledMcpjsonServers", Want: "a list", Got: raw}
		}
		enabled = list
	}
	if !slices.Contains(enabled, any(SelfToolsServer)) {
		enabled = append(enabled, SelfToolsServer)
	}
	doc["enabledMcpjsonServers"] = enabled
	return writeJSONDoc(home, rel, doc)
}

func codexServerTable(herrscherBin string) string {
	quoted := make([]string, 0, len(selfToolsEnv()))
	for _, name := range selfToolsEnv() {
		quoted = append(quoted, tomlString(name))
	}
	return "[mcp_servers." + SelfToolsServer + "]\n" +
		"command = " + tomlString(herrscherBin) + "\n" +
		"args = [\"mcp\"]\n" +
		"env_vars = [" + strings.Join(quoted, ", ") + "]\n" +
		"tool_timeout_sec = " + strconv.Itoa(int(SelfToolsCallWait/time.Second)) + "\n"
}

func writeCodexSelfTools(home homeFS, rel, herrscherBin string) error {
	buf, err := readOrEmpty(home, rel, "")
	if err != nil {
		return err
	}
	doc := make(map[string]any)
	if _, decodeErr := toml.Decode(string(buf), &doc); decodeErr != nil {
		return fmt.Errorf("parse %s: %w", rel, decodeErr)
	}
	servers, err := objectAt(doc, "mcp_servers", "mcp_servers")
	if err != nil {
		return err
	}
	table := codexServerTable(herrscherBin)
	if sameCodexServer(servers[SelfToolsServer], herrscherBin) {
		return nil
	}
	var out []byte
	if _, declared := servers[SelfToolsServer]; declared {
		out, err = replaceCodexServer(doc, servers, table)
	} else {
		out = appendCodexServer(buf, table)
	}
	if err != nil {
		return err
	}
	reread := make(map[string]any)
	if _, decodeErr := toml.Decode(string(out), &reread); decodeErr != nil {
		return fmt.Errorf("encode %s: %w", rel, decodeErr)
	}
	if err := writeSelfToolsFile(home, rel, out); err != nil {
		return fmt.Errorf("write %s: %w", rel, err)
	}
	return nil
}

func sameCodexServer(declared any, herrscherBin string) bool {
	entry, ok := declared.(map[string]any)
	if !ok || len(entry) != 4 || entry[mcpCommandKey] != herrscherBin {
		return false
	}
	timeout, isNumber := entry["tool_timeout_sec"].(int64)
	if !isNumber || timeout != int64(SelfToolsCallWait/time.Second) {
		return false
	}
	return slices.Equal(stringsOf(entry["args"]), []string{mcpVerbArg}) && slices.Equal(stringsOf(entry["env_vars"]), selfToolsEnv())
}

func stringsOf(raw any) []string {
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		text, isText := item.(string)
		if !isText {
			return nil
		}
		out = append(out, text)
	}
	return out
}

func appendCodexServer(existing []byte, table string) []byte {
	out := bytes.TrimRight(existing, "\n")
	if len(out) > 0 {
		out = append(out, '\n', '\n')
	}
	return append(out, table...)
}

func replaceCodexServer(doc, servers map[string]any, table string) ([]byte, error) {
	delete(servers, SelfToolsServer)
	if len(servers) == 0 {
		delete(doc, "mcp_servers")
	}
	var out bytes.Buffer
	if err := toml.NewEncoder(&out).Encode(doc); err != nil {
		return nil, fmt.Errorf("encode the codex configuration: %w", err)
	}
	return appendCodexServer(out.Bytes(), table), nil
}
