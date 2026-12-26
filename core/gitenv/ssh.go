package gitenv

import (
	"context"
	"errors"
	"os"
	"os/exec"
)

const sshCommandPattern = `^core\.sshcommand$`

// ChoosesSSH reports whether the operator chose the ssh git runs in dir: GIT_SSH_COMMAND, GIT_SSH, or a core.sshCommand set outside the repository. The one a repository sets is not a choice of the operator, and git never runs it.
func ChoosesSSH(ctx context.Context, dir string) (bool, error) {
	for _, variable := range []string{"GIT_SSH_COMMAND", "GIT_SSH"} {
		if _, ok := os.LookupEnv(variable); ok {
			return true, nil
		}
	}
	listing, err := gitSettingsOutput(ctx, dir, nil, configVerb, "--show-scope", "-z", "--get-regexp", sshCommandPattern)
	if exited, ok := errors.AsType[*exec.ExitError](err); ok && exited.ExitCode() == 1 {
		return false, nil
	}
	if err != nil {
		return false, SettingsError{Err: err}
	}
	return len(inheritedValues(parseEntries(listing), "core.sshCommand")) > 0, nil
}
