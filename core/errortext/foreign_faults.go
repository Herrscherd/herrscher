package errortext

import (
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/internal/filelock"
)

type foreignFault struct {
	sentinel error
	key      clitext.Key
}

func foreignFaults() []foreignFault {
	return []foreignFault{
		{state.ErrSessionHasProject, clitext.StateFaultSessionHasProject},
		{state.ErrInstanceIDRecorded, clitext.StateFaultInstanceIDRecorded},
		{state.ErrSessionTitle, clitext.StateFaultSessionTitleInvalid},
		{state.ErrSalonInUse, clitext.StateFaultSalonInUse},
		{state.ErrAccountChanged, clitext.HostFaultAccountChanged},
		{contracts.ErrPeerAbsent, clitext.HostFaultPeerAbsent},
		{contracts.ErrPeerNotPermitted, clitext.HostFaultPeerNotPermitted},
		{config.ErrKeysVaultName, clitext.HostFaultKeysVaultName},
		{filelock.ErrNotOwned, clitext.HostFaultLockNotOwned},
		{filelock.ErrSymlink, clitext.HostFaultLockSymlink},
		{filelock.ErrUnsupportedPlatform, clitext.HostFaultLockUnsupportedPlatform},
	}
}

func translateForeignFaults(messages *clitext.Messages, lang i18n.Language, text string, err error) (string, bool) {
	translated := false
	for _, fault := range foreignFaults() {
		if errors.Is(err, fault.sentinel) {
			text = strings.Replace(text, fault.sentinel.Error(), messages.For(lang).Text(fault.key, nil), 1)
			translated = true
		}
	}
	return text, translated
}
