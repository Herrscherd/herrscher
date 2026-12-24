package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/selftools"
)

// EnvSelfTools switches off the herrscher MCP server a session gets in its worktree when set to a false spelling.
const EnvSelfTools = "HERRSCHER_SELF_TOOLS"

type selfToolsProvision func(ctx context.Context, session string) error

type selfToolsDrift struct {
	mu      sync.Mutex
	present func(incarnation string, critical func(name string)) bool
	entries map[string][]string
}

func newSelfToolsDrift(present func(incarnation string, critical func(name string)) bool) *selfToolsDrift {
	return &selfToolsDrift{present: present, entries: make(map[string][]string)}
}

func bindSelfToolsDrift(store *state.State) *selfToolsDrift {
	drift := newSelfToolsDrift(store.WhileSessionPresent)
	store.OnSessionRemoved(drift.clear)
	store.OnSessionRenamed(drift.rename)
	return drift
}

func (d *selfToolsDrift) recordIfPresent(incarnation string, paths []string) (string, bool) {
	var name string
	recorded := d.present(incarnation, func(current string) {
		name = current
		d.record(current, paths)
	})
	return name, recorded
}

func (d *selfToolsDrift) currentName(incarnation, launchedAs string) string {
	name := launchedAs
	d.present(incarnation, func(current string) { name = current })
	return name
}

func (d *selfToolsDrift) clearIfPresent(incarnation string) {
	d.present(incarnation, d.clear)
}

func (d *selfToolsDrift) record(session string, paths []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.entries[session] = paths
}

func (d *selfToolsDrift) clear(session string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.entries, session)
}

func (d *selfToolsDrift) rename(oldName, newName string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	paths, known := d.entries[oldName]
	if !known {
		return
	}
	delete(d.entries, oldName)
	d.entries[newName] = paths
}

func (d *selfToolsDrift) missing() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, session := range slices.Sorted(maps.Keys(d.entries)) {
		for _, path := range d.entries[session] {
			out = append(out, session+": "+path)
		}
	}
	return out
}

func handEditedPaths(err error) []string {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var paths []string
		for _, inner := range joined.Unwrap() {
			paths = append(paths, handEditedPaths(inner)...)
		}
		return paths
	}
	hand, ok := errors.AsType[*agent.HandEditedError](err)
	if !ok {
		return nil
	}
	return []string{hand.Path}
}

func selfToolsPreparer(provision selfToolsProvision, log *slog.Logger, drift *selfToolsDrift, warn func(session, path string)) func(context.Context, state.Session) {
	return func(ctx context.Context, sess state.Session) {
		if provision == nil || sess.Worktree == "" {
			return
		}
		err := provision(ctx, sess.Name)
		edited := handEditedPaths(err)
		switch {
		case len(edited) > 0:
			if name, recorded := drift.recordIfPresent(sess.Incarnation, edited); recorded {
				for _, path := range edited {
					warn(name, path)
				}
			}
		case err == nil:
			drift.clearIfPresent(sess.Incarnation)
		}
		if err != nil {
			log.Warn("self tools not fully materialized", "session", drift.currentName(sess.Incarnation, sess.Name), "err", err)
		}
	}
}

func selfToolsProvisioner(getenv func(string) string, configured config.Config, refresh selfToolsProvision) selfToolsProvision {
	if !selfToolsEnabled(getenv, configured) {
		return nil
	}
	return refresh
}

func selfToolsWorkspaces(getenv func(string) string, configured config.Config) agent.Workspaces {
	return sessionWorkspaces(!selfToolsEnabled(getenv, configured))
}

func sessionWorkspaces(selfToolsOff bool) agent.Workspaces {
	return agent.Workspaces{SelfToolsOff: selfToolsOff, HookWait: approval.HookWait}
}

func selfToolsEnabled(getenv func(string) string, configured config.Config) bool {
	switch strings.ToLower(strings.TrimSpace(getenv(EnvSelfTools))) {
	case "0", "false", "off", "no":
		return false
	case "":
		return !configured.SelfToolsOff()
	default:
		return true
	}
}

// SelfToolsCallWait is how long a self tool waits for the daemon: long enough for the operator to answer the question a refused verb becomes.
func SelfToolsCallWait() time.Duration {
	return agent.SelfToolsCallWait(approval.HookWait)
}

// SessionCommandSocketVar names the variable that carries a session's own command socket, the only one the self tools may dial.
const SessionCommandSocketVar = control.CommandSocketVar

func measuredSelfTools(reg *cli.Registry, configured config.Config, getenv func(string) string, drift *selfToolsDrift) func() health.SelfTools {
	return func() health.SelfTools {
		asked := getenv(EnvSelfToolsExpose)
		if strings.TrimSpace(asked) == "" {
			asked = configured.SelfToolsExpose()
		}
		exposure, err := selftools.ParseExposure(asked)
		facts := resolvePluginWrites(getenv, configured).healthFacts(health.SelfTools{Enabled: selfToolsEnabled(getenv, configured), Exposure: exposureName(exposure, err), Missing: drift.missing()})
		specs, specsErr := reg.Specs(i18n.English)
		if specsErr != nil {
			slog.Warn("self tools: command help texts not fully rendered", "err", specsErr)
		}
		raw, encodeErr := json.Marshal(specs)
		if encodeErr != nil {
			return facts
		}
		tools, size, measureErr := selftools.Measure(raw, exposure)
		if measureErr != nil {
			slog.Warn("self tools: not measured", "err", measureErr)
			return facts
		}
		facts.Tools, facts.SchemaBytes = tools, size
		return facts
	}
}

func exposureName(exposure selftools.Exposure, err error) string {
	if err == nil && exposure == selftools.ExposureAll {
		return "all"
	}
	return "core"
}

// EnvSelfToolsExpose picks how many verbs get a tool of their own: core or all.
const EnvSelfToolsExpose = "HERRSCHER_SELF_TOOLS_EXPOSE"

// EnvSelfToolsBytes carries the weight of the self tools declarations down to the bridge, which reports it in each turn's context sizes.
const EnvSelfToolsBytes = "HERRSCHER_SELF_TOOLS_BYTES"

const selfToolsProbeWait = 10 * time.Second

var errSelfToolsSilent = localized.NewSentinel(clitext.HostFaultSelfToolsSilent, "herrscher mcp answered, but listed no tool")

func selfToolsEnv(socket string) []string {
	return append(gitenv.Environ(), SessionCommandSocketVar+"="+socket)
}

func askSelfToolsServer(ctx context.Context, socket string) (int, error) {
	binary := agent.SelfBin()
	if binary == "" {
		return 0, errSelfToolsSilent
	}
	bounded, cancel := context.WithTimeout(ctx, selfToolsProbeWait)
	defer cancel()
	command := exec.CommandContext(bounded, binary, "mcp")
	command.Env = selfToolsEnv(socket)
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
	return 0, errSelfToolsSilent
}
