package host

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/rtk"
	"github.com/Herrscherd/herrscher/core/language"
)

const (
	condenseUsageKey     = "condense.usage"
	condenseNoSessionKey = "condense.no_session"
	condenseFailedKey    = "condense.failed"
	condenseMarkerKey    = "condense.marker"
	condenseSkippedKey   = "condense.skipped"
	condenseKeep         = 50
	condenseExitUsage    = 2
	condenseArgs         = 4
	limitParam           = "Limit"
)

// RunCondense runs the command that follows `condense --filter <filter> --` once, prints its output condensed by rtk and the path of the file that keeps the complete output, and returns the command's exit code.
func RunCondense(ctx context.Context, messages *Messages, stdout, stderr io.Writer, args []string) int {
	lang := language.Client(slog.Default(), "")
	filter, argv, ok := parseCondenseArgs(args)
	if !ok {
		logWriteFailure(fmt.Fprintln(stderr, messages.owner.text(lang, condenseUsageKey, nil)))
		return condenseExitUsage
	}
	session := strings.TrimSpace(os.Getenv(SessionVar))
	if session == "" {
		logWriteFailure(fmt.Fprintln(stderr, messages.owner.text(lang, condenseNoSessionKey, map[string]any{variableParam: SessionVar})))
		return condenseExitUsage
	}
	job := rtk.Job{
		StateDir: filepath.Dir(DefaultStatePath()),
		Session:  session,
		Binary:   rtkBinaryPath(),
		Filter:   filter,
		Argv:     argv,
		Keep:     condenseKeep,
		Stdout:   stdout,
		Marker: func(path string) string {
			return messages.owner.text(lang, condenseMarkerKey, map[string]any{pathParam: path})
		},
		Skipped: func(limit int64) string {
			return messages.owner.text(lang, condenseSkippedKey, map[string]any{limitParam: limit})
		},
	}
	code, err := rtk.Run(ctx, job)
	if err != nil {
		logWriteFailure(fmt.Fprintln(stderr, messages.owner.text(lang, condenseFailedKey, map[string]any{detailParam: err.Error()})))
	}
	return code
}

func parseCondenseArgs(args []string) (string, []string, bool) {
	if len(args) < condenseArgs || args[0] != condenseFilter || args[1] == "" || args[2] != condenseSplit {
		return "", nil, false
	}
	return args[1], args[3:], true
}

func rtkBinaryPath() string {
	path, err := exec.LookPath(rtk.Binary)
	if err != nil {
		return ""
	}
	return path
}
