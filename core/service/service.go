// Package service installs the `herrscher serve` daemon as a native, boot-started
// background service on Linux (systemd user unit), macOS (launchd LaunchAgent),
// and Windows (Task Scheduler onlogon task).
//
// The design separates a pure planner (BuildPlan / BuildUninstall, testable on
// any OS) from the executor (Install / Uninstall, which writes files and runs
// the platform commands). Secrets never live in the generated unit: every
// platform sources an env file (mode 0600) that holds the gateway secrets et al.,
// and the planner only ever creates that file as an empty template. It never
// overwrites an existing one and never echoes a token.
package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/redact"
	"github.com/Herrscherd/herrscher/core/vault"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	goosLinux       = "linux"
	goosDarwin      = "darwin"
	goosWindows     = "windows"
	flagUser        = "--user"
	subDaemonReload = "daemon-reload"
	cmdLaunchctl    = "launchctl"
	flagTaskName    = "/tn"
	cmdSystemctl    = "systemctl"
	cmdSchtasks     = "schtasks"
)

const (
	linuxUnitName = "herrscher.service"
	macLabel      = "com.vskstudio.herrscher"
	winTaskName   = "herrscher"
)

// Config describes the service to install.
type Config struct {
	GOOS       string
	BinPath    string
	Home       string
	User       string
	EnvFile    string
	HealthAddr string
	ExtraArgs  []string
	SkipStart  bool

	ConfigPath string
	DefaultCmd string

	Lang i18n.Language

	// Path is the PATH the daemon, and so every agent it spawns, runs with.
	// Captured from the installing shell, because a launcher supplies almost
	// nothing (systemd hands a user service /usr/local/bin:/usr/bin) and an agent
	// cannot invoke a tool it cannot find. Empty falls back to the usual dirs.
	Path string

	// EnvVars are the secret env vars the daemon needs, declared by the compiled-in
	// gateways (from their manifests) plus the core owner id. The planner renders
	// the secrets template and the ready-to-start check from these, so the service
	// package never names a concrete gateway's variables itself. DefaultConfig
	// populates it from the plugin registry.
	EnvVars []EnvVar

	// BridgeDrain is how long the daemon waits for its session bridges at the end of a stop.
	BridgeDrain time.Duration
}

// Surroundings is what the rest of the daemon brings to its service: the settings it reads and the time its bridges take to stop.
type Surroundings struct {
	Settings    []HostSetting
	BridgeDrain time.Duration
}

// HostSetting is one environment variable the daemon reads for itself, with the catalog key of its help.
type HostSetting struct {
	Env  string
	Help clitext.Key
}

// EnvVar is one secret the daemon reads from its env file, sourced from a
// gateway manifest's declared config. The planner turns each into a template
// line; Required ones gate whether install starts the service immediately.
type EnvVar struct {
	Key      string
	Help     string
	Required bool
}

// FileWrite is one file the plan writes. Template files are written only when
// missing (so an install never clobbers the user's secrets).
type FileWrite struct {
	Path     string
	Content  string
	Mode     os.FileMode
	Template bool
}

// Command is one shell command the plan runs. IgnoreErr commands are best-effort
// (e.g. unloading a service that isn't loaded yet).
type Command struct {
	Argv      []string
	IgnoreErr bool
}

// Plan is the full set of side effects for an install or uninstall.
type Plan struct {
	Files    []FileWrite
	Commands []Command
	Notes    []string
}

func goos(cfg Config) string {
	if cfg.GOOS != "" {
		return cfg.GOOS
	}
	return runtime.GOOS
}

func serveArgs(cfg Config) []string {
	args := []string{"serve"}
	if cfg.EnvFile != "" {
		args = append(args, "--env-file", cfg.EnvFile)
	}
	return append(args, cfg.ExtraArgs...)
}

const (
	privateFileMode = 0o600
	privateDirMode  = 0o750
	unitFileMode    = 0o644
)

var (
	errUnsupportedOS     = errors.New("unsupported OS")
	errNoSourceDir       = errors.New("no source dir set")
	errNotSourceCheckout = errors.New("not a herrscher source checkout")
	errNoGoToolchain     = errors.New("go toolchain not found in PATH")
	errNoBinaryPath      = errors.New("no binary path to smoke-test")
)

type envHelp struct {
	host   clitext.Key
	plugin string
}

func ownerSetting() HostSetting {
	return HostSetting{Env: "HERRSCHER_OWNER_ID", Help: clitext.ServiceEnvOwnerID}
}

func renderEnvTemplate(vars []EnvVar) string {
	var buf strings.Builder
	buf.WriteString("# herrscher daemon settings: keep private (chmod 600), never commit.\n")
	buf.WriteString("# Secrets are not written here: store each one with herrscher env set KEY.\n")
	buf.WriteString("# Fill these in, then restart the service.\n")
	for index := range vars {
		value := &vars[index]
		if vault.IsSecretEnv(value.Key) {
			continue
		}
		if value.Help != "" {
			fmt.Fprintf(&buf, "# %s\n", value.Help)
		}
		fmt.Fprintf(&buf, "%s=\n", value.Key)
	}
	return buf.String()
}

func envFileWrite(c Config) FileWrite {
	return FileWrite{Path: c.EnvFile, Content: renderEnvTemplate(c.EnvVars), Mode: privateFileMode, Template: true}
}

// BuildPlan returns the install plan for c's target OS. Every platform also
// scaffolds the declarative config.json (template, never clobbered).
func BuildPlan(messages *clitext.Messages, cfg Config) (Plan, error) {
	var plan Plan
	var err error
	switch goos(cfg) {
	case goosLinux:
		plan, err = linuxPlan(messages, cfg)
	case goosDarwin:
		plan, err = macPlan(messages, cfg)
	case goosWindows:
		plan, err = windowsPlan(messages, cfg)
	default:
		return Plan{}, unsupportedOS(messages, cfg)
	}
	if err != nil {
		return Plan{}, err
	}
	if cfg.ConfigPath != "" {
		plan.Files = append(plan.Files, configFileWrite(cfg))
	}
	return plan, nil
}

func configFileWrite(c Config) FileWrite {
	return FileWrite{Path: c.ConfigPath, Content: config.Template(c.DefaultCmd, c.HealthAddr), Mode: unitFileMode, Template: true}
}

// BuildUninstall returns the uninstall plan for c's target OS.
func BuildUninstall(messages *clitext.Messages, cfg Config) (Plan, error) {
	switch goos(cfg) {
	case goosLinux:
		unit := filepath.Join(cfg.Home, ".config", "systemd", "user", linuxUnitName)
		return Plan{Commands: []Command{
			{Argv: []string{cmdSystemctl, flagUser, "disable", "--now", linuxUnitName}, IgnoreErr: true},
			{Argv: []string{"rm", "-f", unit}},
			{Argv: []string{cmdSystemctl, flagUser, subDaemonReload}, IgnoreErr: true},
		}}, nil
	case goosDarwin:
		plist := filepath.Join(cfg.Home, "Library", "LaunchAgents", macLabel+".plist")
		return Plan{Commands: []Command{
			{Argv: []string{cmdLaunchctl, "unload", "-w", plist}, IgnoreErr: true},
			{Argv: []string{"rm", "-f", plist}},
		}}, nil
	case goosWindows:
		return Plan{Commands: []Command{
			{Argv: []string{cmdSchtasks, "/delete", flagTaskName, winTaskName, "/f"}},
		}}, nil
	default:
		return Plan{}, unsupportedOS(messages, cfg)
	}
}

func unsupportedOS(messages *clitext.Messages, cfg Config) error {
	return messages.Failure(cfg.language(), errUnsupportedOS, clitext.ServiceUnsupportedOS, clitext.Params{clitext.ParamOS: strconv.Quote(goos(cfg))})
}

func (c Config) language() i18n.Language {
	return i18n.Resolve(c.Lang)
}

// StatusCommand returns the command that reports whether the service is active.
func StatusCommand(messages *clitext.Messages, cfg Config) (Command, error) {
	switch goos(cfg) {
	case goosLinux:
		return Command{Argv: []string{cmdSystemctl, flagUser, "status", linuxUnitName}, IgnoreErr: true}, nil
	case goosDarwin:
		return Command{Argv: []string{cmdLaunchctl, "list", macLabel}, IgnoreErr: true}, nil
	case goosWindows:
		return Command{Argv: []string{cmdSchtasks, "/query", flagTaskName, winTaskName, "/v"}, IgnoreErr: true}, nil
	default:
		return Command{}, unsupportedOS(messages, cfg)
	}
}

// RestartCommands returns the platform commands that restart the running
// service. Some platforms need more than one (stop then start).
func RestartCommands(messages *clitext.Messages, cfg Config) ([]Command, error) {
	switch goos(cfg) {
	case goosLinux:
		return []Command{{Argv: []string{cmdSystemctl, flagUser, "restart", linuxUnitName}}}, nil
	case goosDarwin:
		target := fmt.Sprintf("gui/%d/%s", os.Getuid(), macLabel)
		return []Command{{Argv: []string{cmdLaunchctl, "kickstart", "-k", target}}}, nil
	case goosWindows:
		return []Command{
			{Argv: []string{cmdSchtasks, "/end", flagTaskName, winTaskName}, IgnoreErr: true},
			{Argv: []string{cmdSchtasks, "/run", flagTaskName, winTaskName}},
		}, nil
	default:
		return nil, unsupportedOS(messages, cfg)
	}
}

// Restart restarts the service inline (for a separate caller process, e.g. the
// `herrscher service restart` CLI, never the daemon restarting itself).
func Restart(ctx context.Context, messages *clitext.Messages, c Config) error {
	cmds, err := RestartCommands(messages, c)
	if err != nil {
		return err
	}
	for _, cmd := range cmds {
		if err := runCommand(ctx, cmd); err != nil {
			return err
		}
	}
	return nil
}

// RestartDetached restarts the service out-of-band so it survives the caller
// being killed mid-restart, required when the daemon restarts *itself* (e.g.
// from /service restart). On Linux the daemon shares the unit's cgroup, which
// systemd kills on stop, so the restart is scheduled as a transient timer unit
// (systemd-run) that lives outside that cgroup. launchd/Task Scheduler manage
// the service from a separate process domain, so a normal restart already
// survives there.
func RestartDetached(ctx context.Context, messages *clitext.Messages, cfg Config) error {
	if goos(cfg) == goosLinux {
		return runCommand(ctx, Command{Argv: []string{
			"systemd-run", flagUser, "--on-active=3",
			"--timer-property=AccuracySec=100ms",
			cmdSystemctl, flagUser, "restart", linuxUnitName,
		}})
	}
	return Restart(ctx, messages, cfg)
}

func validateSource(messages *clitext.Messages, lang i18n.Language, src string) error {
	if src == "" {
		return messages.Failure(lang, errNoSourceDir, clitext.ServiceNoSourceDir, nil)
	}
	data, err := os.ReadFile(filepath.Clean(filepath.Join(src, "go.mod")))
	if err != nil {
		return messages.CausedFailure(lang, fmt.Errorf("%w: %w", errNotSourceCheckout, err), clitext.ServiceNotCheckoutNoModule, clitext.Params{clitext.ParamPath: src})
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "module github.com/Herrscherd/herrscher" {
			return nil
		}
	}
	return messages.Failure(lang, errNotSourceCheckout, clitext.ServiceNotCheckoutWrongModule, clitext.Params{clitext.ParamPath: src})
}

// Pull fast-forwards the source checkout. --ff-only fails loudly rather than
// creating a merge commit when local and remote have diverged.
func Pull(ctx context.Context, messages *clitext.Messages, lang i18n.Language, src string) error {
	if err := validateSource(messages, lang, src); err != nil {
		return err
	}
	if out, err := runCapture(ctx, src, "git", "pull", "--ff-only"); err != nil {
		return messages.CausedFailure(lang, err, clitext.ServiceGitPullFailed, clitext.Params{clitext.ParamOutput: redact.Output(out)})
	}
	return nil
}

// Build compiles the herrscher binary from src to binPath. `go build -o` writes a
// new file and renames it into place, so replacing the live binary is safe while
// the daemon runs (the restart then picks up the new file).
func Build(ctx context.Context, messages *clitext.Messages, lang i18n.Language, src, binPath string) error {
	if err := validateSource(messages, lang, src); err != nil {
		return err
	}
	if _, err := exec.LookPath("go"); err != nil {
		return messages.Failure(lang, errNoGoToolchain, clitext.ServiceNoGoToolchain, nil)
	}
	if out, err := runCapture(ctx, src, "go", "build", "-o", binPath, "."); err != nil {
		return messages.CausedFailure(lang, err, clitext.ServiceGoBuildFailed, clitext.Params{clitext.ParamOutput: redact.Output(out)})
	}
	return nil
}

// BuildFor compiles the herrscher binary from src to binPath for another
// platform. It is Build with GOOS/GOARCH pinned and cgo off: cross-compiling a
// cgo binary would need a cross toolchain, and herrscher needs none. This is how
// a host is provisioned, so the remote binary carries the modules composed in src.
func BuildFor(ctx context.Context, messages *clitext.Messages, lang i18n.Language, src, binPath, goos, goarch string) error {
	if err := validateSource(messages, lang, src); err != nil {
		return err
	}
	if _, err := exec.LookPath("go"); err != nil {
		return messages.Failure(lang, errNoGoToolchain, clitext.ServiceNoGoToolchain, nil)
	}
	cmd := exec.CommandContext(ctx, "go", "build", "-o", binPath, ".")
	cmd.Dir = src
	cmd.Env = append(gitenv.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+goarch)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return messages.CausedFailure(lang, err, clitext.ServiceGoBuildForFailed, clitext.Params{
			clitext.ParamOS:     goos,
			clitext.ParamArch:   goarch,
			clitext.ParamOutput: redact.Output(out),
		})
	}
	return nil
}

// SourceVersion returns the short commit of the source checkout, or "" if it
// can't be determined (best-effort, for user-facing messages only).
func SourceVersion(ctx context.Context, src string) string {
	out, err := runCapture(ctx, src, "git", "rev-parse", "--short", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Smoke runs the freshly built binary with `--help`, which prints usage and
// exits 0 without touching the network. A non-zero exit means the new binary is
// broken (won't even parse its CLI), so the caller must not restart into it. The
// daemon keeps running its old in-memory image; only the on-disk file changed.
func Smoke(ctx context.Context, messages *clitext.Messages, lang i18n.Language, binPath string) error {
	if binPath == "" {
		return messages.Failure(lang, errNoBinaryPath, clitext.ServiceNoBinaryPath, nil)
	}
	if out, err := runCapture(ctx, "", binPath, "--help"); err != nil {
		return messages.CausedFailure(lang, err, clitext.ServiceSmokeFailed, clitext.Params{
			clitext.ParamPath:   binPath,
			clitext.ParamOutput: redact.Output(out),
		})
	}
	return nil
}

// InstalledBinPath returns the binary path baked into the installed service
// unit's ExecStart, so `service update` rebuilds the binary the service actually
// runs, not whatever binary happened to invoke the CLI (running it from a build
// dir would otherwise rebuild that throwaway binary and leave the daemon stale).
// Returns ("", false) when it can't be determined: unit absent, or an OS whose
// launcher this doesn't parse (only the linux systemd unit is read).
func InstalledBinPath(cfg Config) (string, bool) {
	if goos(cfg) != goosLinux {
		return "", false
	}
	data, err := os.ReadFile(filepath.Join(cfg.Home, ".config", "systemd", "user", linuxUnitName))
	if err != nil {
		return "", false
	}
	for _, line := range strings.Split(string(data), "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "ExecStart=")
		if !ok {
			continue
		}
		if bin := firstToken(rest); bin != "" {
			return bin, true
		}
	}
	return "", false
}

func firstToken(token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return ""
	}
	if token[0] == '"' {
		if i := strings.IndexByte(token[1:], '"'); i >= 0 {
			return token[1 : 1+i]
		}
		return token[1:]
	}
	if i := strings.IndexByte(token, ' '); i >= 0 {
		return token[:i]
	}
	return token
}

// Update pulls (optional), rebuilds, smoke-tests, and restarts the service
// inline. Used by the `herrscher service update` CLI (a separate process from the
// daemon).
func Update(ctx context.Context, messages *clitext.Messages, cfg Config, src string, pull bool) error {
	lang := clitext.ClientLanguage()
	if pull {
		if err := Pull(ctx, messages, lang, src); err != nil {
			return err
		}
	}
	if err := Build(ctx, messages, lang, src, cfg.BinPath); err != nil {
		return err
	}
	if err := Smoke(ctx, messages, lang, cfg.BinPath); err != nil {
		return err
	}
	changed, err := syncUnitPath(cfg)
	if err != nil {
		return err
	}
	if changed {
		if err := runCommand(ctx, Command{Argv: []string{cmdSystemctl, flagUser, subDaemonReload}}); err != nil {
			return err
		}
		note, err := messages.Text(cfg.language(), clitext.ServiceNoteUnitPath, nil)
		if err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, note)
	}
	return Restart(ctx, messages, cfg)
}

func syncUnitPath(cfg Config) (bool, error) {
	if goos(cfg) != goosLinux {
		return false, nil
	}
	path := filepath.Clean(filepath.Join(cfg.Home, ".config", "systemd", "user", linuxUnitName))
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	want := unitPathLine(cfg)
	lines := strings.Split(string(data), "\n")
	for idx, line := range lines {
		if !isUnitPathLine(line) {
			continue
		}
		if line == want {
			return false, nil
		}
		lines[idx] = want
		return true, atomicfile.Write(path, []byte(strings.Join(lines, "\n")), unitFileMode)
	}
	for idx, l := range lines {
		if strings.TrimSpace(l) != "[Service]" {
			continue
		}
		lines = append(lines[:idx+1], append([]string{want}, lines[idx+1:]...)...)
		return true, atomicfile.Write(path, []byte(strings.Join(lines, "\n")), unitFileMode)
	}
	return false, nil
}

func unitPathLine(c Config) string {
	return "Environment=" + systemdQuote("PATH="+daemonPath(c))
}

func isUnitPathLine(l string) bool {
	return strings.HasPrefix(l, "Environment=PATH=") || strings.HasPrefix(l, `Environment="PATH=`)
}

func daemonPath(cfg Config) string {
	var out []string
	seen := make(map[string]bool)
	add := func(dir string) {
		if dir == "" || seen[dir] || strings.ContainsAny(dir, "\n\r") || !volatileFree(dir) {
			return
		}
		seen[dir] = true
		out = append(out, dir)
	}
	if cfg.BinPath != "" {
		add(filepath.Dir(cfg.BinPath))
	}
	if cfg.Home != "" {
		add(filepath.Join(cfg.Home, ".local", "bin"))
	}
	for _, dir := range strings.Split(cfg.Path, ":") {
		add(dir)
	}
	for _, dir := range []string{"/usr/local/bin", "/usr/bin", "/bin"} {
		add(dir)
	}
	return strings.Join(out, ":")
}

func volatileFree(dir string) bool {
	if !strings.HasPrefix(dir, "/") {
		return false
	}
	clean := filepath.Clean(dir)
	for _, bad := range []string{"/tmp", "/var/tmp", "/dev/shm", "/run/user"} {
		if clean == bad || strings.HasPrefix(clean, bad+"/") {
			return false
		}
	}
	return true
}

// StopTeardownGrace is the teardown window the daemon gives each session and each stop phase.
const StopTeardownGrace = 5 * time.Second

// StopPersistGrace is how long a stop waits for persistent writes already in flight.
const StopPersistGrace = 2 * time.Second

const (
	stopTeardownWindows = 6
	stopMargin          = 10 * time.Second
)

func (c Config) stopTimeout() time.Duration {
	return stopTeardownWindows*StopTeardownGrace + StopPersistGrace + c.BridgeDrain + stopMargin
}

func (c Config) stopSeconds() string {
	return strconv.Itoa(int(c.stopTimeout() / time.Second))
}

func linuxPlan(messages *clitext.Messages, cfg Config) (Plan, error) {
	unit := filepath.Join(cfg.Home, ".config", "systemd", "user", linuxUnitName)
	content := "[Unit]\n" +
		"Description=herrscher gateway daemon\n" +
		"After=network-online.target\n" +
		"Wants=network-online.target\n" +
		"StartLimitIntervalSec=60\n" +
		"StartLimitBurst=5\n\n" +
		"[Service]\n" +
		"Type=simple\n" +
		unitPathLine(cfg) + "\n" +
		"ExecStart=" + joinQuoted(systemdQuote, cfg.BinPath, serveArgs(cfg)) + "\n" +
		"Restart=always\n" +
		"RestartSec=3\n" +
		"TimeoutStopSec=" + cfg.stopSeconds() + "s\n\n" +
		"[Install]\n" +
		"WantedBy=default.target\n"
	cmds := []Command{
		{Argv: []string{cmdSystemctl, flagUser, subDaemonReload}},
	}
	if cfg.SkipStart {
		cmds = append(cmds, Command{Argv: []string{cmdSystemctl, flagUser, "enable", linuxUnitName}})
	} else {
		cmds = append(cmds, Command{Argv: []string{cmdSystemctl, flagUser, "enable", "--now", linuxUnitName}})
	}
	if cfg.User != "" {
		cmds = append(cmds, Command{Argv: []string{"loginctl", "enable-linger", cfg.User}, IgnoreErr: true})
	}
	note, err := startNote(messages, cfg, "systemctl --user start "+linuxUnitName)
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Files:    []FileWrite{{Path: unit, Content: content, Mode: unitFileMode}, envFileWrite(cfg)},
		Commands: cmds,
		Notes:    []string{note},
	}, nil
}

func macPlan(messages *clitext.Messages, cfg Config) (Plan, error) {
	plist := filepath.Join(cfg.Home, "Library", "LaunchAgents", macLabel+".plist")
	logPath := filepath.Join(cfg.Home, ".local", "state", "herrscher", "herrscher.log")
	argv := append([]string{cfg.BinPath}, serveArgs(cfg)...)
	var progArgs strings.Builder
	for _, a := range argv {
		progArgs.WriteString("    <string>" + xmlEscape(a) + "</string>\n")
	}
	content := xmlHeader +
		"<plist version=\"1.0\">\n<dict>\n" +
		"  <key>Label</key><string>" + macLabel + "</string>\n" +
		"  <key>ProgramArguments</key>\n  <array>\n" +
		progArgs.String() +
		"  </array>\n" +
		"  <key>EnvironmentVariables</key>\n  <dict>\n" +
		"    <key>PATH</key><string>" + xmlEscape(daemonPath(cfg)) + "</string>\n" +
		"  </dict>\n" +
		"  <key>RunAtLoad</key><true/>\n" +
		"  <key>KeepAlive</key><true/>\n" +
		"  <key>ExitTimeOut</key><integer>" + cfg.stopSeconds() + "</integer>\n" +
		"  <key>StandardOutPath</key><string>" + xmlEscape(logPath) + "</string>\n" +
		"  <key>StandardErrorPath</key><string>" + xmlEscape(logPath) + "</string>\n" +
		"</dict>\n</plist>\n"
	cmds := []Command{
		{Argv: []string{cmdLaunchctl, "unload", "-w", plist}, IgnoreErr: true},
	}
	if !cfg.SkipStart {
		cmds = append(cmds, Command{Argv: []string{cmdLaunchctl, "load", "-w", plist}})
	}
	note, err := startNote(messages, cfg, "launchctl load -w "+plist)
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Files:    []FileWrite{{Path: plist, Content: content, Mode: unitFileMode}, envFileWrite(cfg)},
		Commands: cmds,
		Notes:    []string{note},
	}, nil
}

func windowsPlan(messages *clitext.Messages, cfg Config) (Plan, error) {
	launcher := filepath.Join(cfg.Home, "AppData", "Local", "herrscher", "herrscher-serve.cmd")
	content := "@echo off\r\n" +
		joinQuoted(cmdQuote, cfg.BinPath, serveArgs(cfg)) + "\r\n"
	note, err := messages.Text(cfg.language(), clitext.ServiceNoteWindowsEdit, clitext.Params{clitext.ParamEnvFile: cfg.EnvFile, clitext.ParamTask: winTaskName})
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Files: []FileWrite{{Path: launcher, Content: content, Mode: unitFileMode}, envFileWrite(cfg)},
		Commands: []Command{
			{Argv: []string{cmdSchtasks, "/create", flagTaskName, winTaskName, "/tr", launcher, "/sc", "onlogon", "/rl", "limited", "/f"}},
		},
		Notes: []string{note},
	}, nil
}

const xmlHeader = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
`

func xmlEscape(value string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(value)
}

func startNote(messages *clitext.Messages, cfg Config, startCmd string) (string, error) {
	if cfg.SkipStart {
		return messages.Text(cfg.language(), clitext.ServiceNoteNotStarted, clitext.Params{clitext.ParamEnvFile: cfg.EnvFile, clitext.ParamStart: startCmd})
	}
	return messages.Text(cfg.language(), clitext.ServiceNoteRunning, clitext.Params{clitext.ParamEnvFile: cfg.EnvFile})
}

func envFileHasRequired(ctx context.Context, path string, vars []EnvVar) bool {
	required := requiredEnvKeys(vars)
	if len(required) == 0 {
		return true
	}
	inVault, err := vault.EnvNames(ctx, vault.DefaultDir())
	if err != nil {
		return false
	}
	set := fileEnvKeys(path)
	for _, name := range required {
		if vault.IsSecretEnv(name) && !slices.Contains(inVault, name) {
			return false
		}
		if !vault.IsSecretEnv(name) && !set[name] {
			return false
		}
	}
	return true
}

func requiredEnvKeys(vars []EnvVar) []string {
	var required []string
	for _, value := range vars {
		if value.Required {
			required = append(required, value.Key)
		}
	}
	return required
}

func fileEnvKeys(path string) map[string]bool {
	set := make(map[string]bool)
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return set
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(v) != "" {
			set[strings.TrimSpace(k)] = true
		}
	}
	return set
}

func joinQuoted(quote func(string) string, bin string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quote(bin))
	for _, a := range args {
		parts = append(parts, quote(a))
	}
	return strings.Join(parts, " ")
}

func systemdQuote(value string) string {
	if value == "" {
		return `""`
	}
	if !strings.ContainsAny(value, " \t\n\"\\'") {
		return value
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(value) + `"`
}

func cmdQuote(value string) string {
	if value == "" {
		return `""`
	}
	if !strings.ContainsAny(value, " \t\"") {
		return value
	}
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

// DefaultConfig fills a Config from the current environment (binary path, home,
// user, default env-file location and health address) and its surroundings.
func DefaultConfig(messages *clitext.Messages, around Surroundings) (Config, error) {
	lang := clitext.ClientLanguage()
	translator := messages.For(lang)
	bin, err := os.Executable()
	if err != nil {
		return Config{}, messages.CausedFailure(lang, err, clitext.ServiceLocateBinary, nil)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, messages.CausedFailure(lang, err, clitext.ServiceLocateHome, nil)
	}
	uname := ""
	if current, userErr := user.Current(); userErr == nil {
		uname = current.Username
	}
	if translatorErr := translator.Err(); translatorErr != nil {
		return Config{}, translatorErr
	}
	envVars, err := registryEnvVars(translator, around.Settings)
	if err != nil {
		return Config{}, err
	}
	return Config{
		Lang:       lang,
		BinPath:    bin,
		Home:       home,
		User:       uname,
		EnvFile:    DefaultEnvFile(home),
		ConfigPath: filepath.Join(home, ".config", "herrscher", "config.json"),
		HealthAddr: "127.0.0.1:8787",
		EnvVars:    envVars,
		Path:       os.Getenv("PATH"),

		BridgeDrain: around.BridgeDrain,
	}, nil
}

func registryEnvVars(translator *clitext.Translator, settings []HostSetting) ([]EnvVar, error) {
	seen := make(map[string]bool)
	var out []EnvVar
	var failures []error
	gateways := contracts.Default.Gateways()
	for idx := range gateways {
		vars, errs := pluginEnvVars(translator, &gateways[idx], seen)
		out = append(out, vars...)
		failures = append(failures, errs...)
	}
	vars, errs := hostEnvVars(translator, settings, seen)
	out = append(out, vars...)
	failures = append(failures, errs...)
	return out, errors.Join(failures...)
}

func pluginEnvVars(translator *clitext.Translator, gateway *contracts.Plugin, seen map[string]bool) ([]EnvVar, []error) {
	var out []EnvVar
	var failures []error
	for index := range gateway.Manifest.Config {
		setting := &gateway.Manifest.Config[index]
		if setting.Env == "" || seen[setting.Env] {
			continue
		}
		seen[setting.Env] = true
		help, err := renderHelp(translator, envHelp{plugin: setting.Help})
		if err != nil {
			failures = append(failures, fmt.Errorf("plugin %s setting %s: %w", gateway.Manifest.Kind, setting.Key, err))
		}
		out = append(out, EnvVar{Key: setting.Env, Help: help, Required: setting.Required})
	}
	return out, failures
}

func hostEnvVars(translator *clitext.Translator, settings []HostSetting, seen map[string]bool) ([]EnvVar, []error) {
	var out []EnvVar
	var failures []error
	for _, setting := range append([]HostSetting{ownerSetting()}, settings...) {
		if seen[setting.Env] {
			continue
		}
		help, err := renderHelp(translator, envHelp{host: setting.Help})
		if err != nil {
			failures = append(failures, fmt.Errorf("host setting %s: %w", setting.Env, err))
		}
		out = append(out, EnvVar{Key: setting.Env, Help: help})
	}
	return out, failures
}

func renderHelp(translator *clitext.Translator, help envHelp) (string, error) {
	switch {
	case help.host != "":
		return translator.Render(help.host, nil)
	case help.plugin != "":
		return translator.Render(clitext.ExternalKey(help.plugin), nil)
	default:
		return "", nil
	}
}

// Install runs the install plan for the current OS: it writes the unit/launcher
// and secrets template, then enables and starts the service.
func Install(ctx context.Context, messages *clitext.Messages, cfg Config) error {
	if !envFileHasRequired(ctx, cfg.EnvFile, cfg.EnvVars) {
		cfg.SkipStart = true
	}
	plan, err := BuildPlan(messages, cfg)
	if err != nil {
		return err
	}
	return runPlan(ctx, messages, plan)
}

// Uninstall stops and removes the service for the current OS.
func Uninstall(ctx context.Context, messages *clitext.Messages, c Config) error {
	plan, err := BuildUninstall(messages, c)
	if err != nil {
		return err
	}
	return runPlan(ctx, messages, plan)
}

// Status prints the platform's service status to stdout/stderr.
func Status(ctx context.Context, messages *clitext.Messages, c Config) error {
	cmd, err := StatusCommand(messages, c)
	if err != nil {
		return err
	}
	return runCommand(ctx, cmd)
}

func runPlan(ctx context.Context, messages *clitext.Messages, plan Plan) error {
	for _, f := range plan.Files {
		if err := writeFile(messages, f); err != nil {
			return err
		}
	}
	for _, cmd := range plan.Commands {
		if err := runCommand(ctx, cmd); err != nil {
			return err
		}
	}
	for _, n := range plan.Notes {
		fmt.Fprintln(os.Stderr, n)
	}
	return nil
}

func writeFile(messages *clitext.Messages, write FileWrite) error {
	lang := clitext.ClientLanguage()
	if write.Template {
		switch _, err := os.Stat(write.Path); {
		case err == nil:
			return nil
		case !errors.Is(err, fs.ErrNotExist):
			return messages.CausedFailure(lang, err, clitext.ServiceStatFailed, clitext.Params{clitext.ParamPath: write.Path})
		}
	}
	dir := filepath.Dir(write.Path)
	if err := os.MkdirAll(dir, privateDirMode); err != nil {
		return messages.CausedFailure(lang, err, clitext.ServiceMkdirFailed, clitext.Params{clitext.ParamPath: dir})
	}
	if err := atomicfile.Write(write.Path, []byte(write.Content), write.Mode); err != nil {
		return messages.CausedFailure(lang, err, clitext.ServiceWriteFailed, clitext.Params{clitext.ParamPath: write.Path})
	}
	return nil
}

func runCapture(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = gitenv.Environ()
	if name == "git" {
		cmd = gitenv.CommandIn(ctx, dir, args...)
	}
	cmd.Env = append(cmd.Env, gitenv.NonInteractive)
	out, err := cmd.CombinedOutput()
	return []byte(strings.TrimSpace(string(out))), err
}

func runCommand(ctx context.Context, cmd Command) error {
	if len(cmd.Argv) == 0 {
		return nil
	}
	execCmd := exec.CommandContext(ctx, cmd.Argv[0], cmd.Argv[1:]...)
	execCmd.Stdout, execCmd.Stderr = os.Stderr, os.Stderr
	if err := execCmd.Run(); err != nil && !cmd.IgnoreErr {
		return fmt.Errorf("%s: %w", strings.Join(cmd.Argv, " "), err)
	}
	return nil
}

// DefaultEnvFile is the settings file the installed service passes to serve for the given home directory.
func DefaultEnvFile(home string) string {
	return filepath.Join(home, ".config", "herrscher", "herrscher.env")
}
