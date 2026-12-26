package gitenv_test

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestChoosesSSHRefusesToGuessWhenTheConfigurationIsUnreadable(t *testing.T) {
	gitenvtest.WithoutChosenSSH(t)
	gitenvtest.IsolateGlobalConfig(t, "[core\n")
	_, err := gitenv.ChoosesSSH(t.Context(), t.TempDir())
	if _, unreadable := errors.AsType[gitenv.SettingsError](err); !unreadable {
		t.Fatalf("ChoosesSSH with a broken global configuration = %v, want a SettingsError", err)
	}
}
