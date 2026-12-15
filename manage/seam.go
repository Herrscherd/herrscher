package manage

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

var errUnknownAction = localized.CauseError("unknown plugin action")

// PluginOps is the programmatic half of the plugin verbs, for a front end that
// asks the two confirmations itself. The CLI answers them inline and so runs
// through apply; an event loop cannot block on a menu it has not drawn yet, so
// it drives the same work in phases and calls Restore when the operator asks.
type PluginOps struct {
	messages *clitext.Messages
	dir      string
	saved    map[string][]byte
}

// NewPluginOps binds the operations to a host module, resolved the same way the
// CLI resolves it.
func NewPluginOps(messages *clitext.Messages, hostDir string) (*PluginOps, error) {
	dir, err := resolveHost(messages, hostDir)
	if err != nil {
		return nil, err
	}
	return &PluginOps{messages: messages, dir: dir}, nil
}

// List reports every compiled-in module with its installed version, its pin
// state and the newest published version, degrading unknowns to "?" rather than
// failing: knowing what is compiled in does not depend on being online.
func (o *PluginOps) List(ctx context.Context) ([]PluginVersion, error) {
	src, err := os.ReadFile(filepath.Join(o.dir, manifestFile))
	if err != nil {
		return nil, failure(o.messages, err, clitext.ManageReadFailed, clitext.Params{clitext.ParamPath: manifestFile, clitext.ParamErr: err.Error()})
	}
	return pluginVersions(ctx, o.messages, o.dir, string(src))
}

// Versions lists what a module has published, newest last.
func (o *PluginOps) Versions(ctx context.Context, module string) ([]string, error) {
	return availableVersions(ctx, o.messages, goToolchain{messages: o.messages, dir: o.dir}, module)
}

// Findings reports what is known against a requested version before anything is
// written.
func (o *PluginOps) Findings(ctx context.Context, module, version string) []string {
	return addFindings(ctx, o.messages, o.dir, module, version)
}

// Apply saves the composition, then runs the change. It never restores on its
// own: the caller owns that decision and calls Restore for it.
func (o *PluginOps) Apply(ctx context.Context, action, module, version string) (string, error) {
	o.saved = nil

	if action == verbPin || action == verbUnpin {
		return "", pinModule(o.messages, o.dir, module, action == verbPin)
	}

	saved, err := saveComposition(o.messages, o.dir)
	if err != nil {
		return "", err
	}
	o.saved = saved

	switch action {
	case verbRemove:
		src, err := os.ReadFile(filepath.Join(o.dir, manifestFile))
		if err != nil {
			return "", failure(o.messages, err, clitext.ManageReadFailed, clitext.Params{clitext.ParamPath: manifestFile, clitext.ParamErr: err.Error()})
		}
		out, _, err := removePlugin(o.messages, string(src), module)
		if err != nil {
			return "", err
		}
		if err := atomicfile.Write(filepath.Join(o.dir, manifestFile), []byte(out), modeFile); err != nil {
			return "", err
		}
		return o.run(ctx, buildCommands())
	case "bump":
		return o.run(ctx, append([][]string{{"go", verbGet, "-u", module}}, buildCommands()...))
	case "version":
		return o.run(ctx, addCommands(module, version))
	}
	return "", failure(o.messages, errUnknownAction, clitext.ManageUnknownAction, clitext.Params{clitext.ParamAction: strconv.Quote(action)})
}

// Restore puts the composition back as it was before the last Apply.
func (o *PluginOps) Restore() error {
	if o.saved == nil {
		return nil
	}
	return restoreComposition(o.messages, o.dir, o.saved)
}

func (o *PluginOps) run(ctx context.Context, cmds [][]string) (string, error) {
	var log strings.Builder
	for _, cmd := range cmds {
		log.WriteString("+ " + strings.Join(cmd, " ") + "\n")
		cmd := exec.CommandContext(ctx, cmd[0], cmd[1:]...)
		cmd.Dir = o.dir
		out, err := cmd.CombinedOutput()
		log.Write(out)
		if err != nil {
			return log.String(), err
		}
	}
	return log.String(), nil
}
