package host

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
)

// The parameter names of the local service verbs.
const (
	ServiceParamHealthAddr = "health-addr"
	ServiceParamEnvFile    = "env-file"
	ServiceParamCmd        = "cmd"
	ServiceParamSource     = "source"
	ServiceParamNoPull     = manager.ServiceParamNoPull
	serviceCmdInstall      = "install"
	serviceCmdUninstall    = "uninstall"
	serviceCmdStatus       = "status"
	serviceCmdUpdate       = "update"
	nsService              = "service"
)

// ParseService analyses the arguments of a local service verb against its declaration, without any daemon state.
func ParseService(messages *clitext.Messages, sub string, args []string) (contracts.Input, error) {
	var failures []error
	leaf := serviceLocalLeaf(sub, &failures)
	if err := errors.Join(failures...); err != nil {
		return contracts.Input{}, err
	}
	return parseFamilyLeaf(messages, nsService, sub, leaf, args)
}

func serviceLocalLeaf(sub string, failures *[]error) contracts.LeafNode {
	if sub == serviceCmdUpdate {
		return manager.ServiceUpdateLeaf(parseOnlyRun, failures).ValueParam(ServiceParamSource, clitext.ServiceFlagSource, false)
	}
	leaf := contracts.Leaf(cli.TreeName(sub, failures), contracts.EffectAdmin, parseOnlyRun).
		ValueParam(ServiceParamHealthAddr, clitext.ServiceFlagHealthAddr, false).
		ValueParam(ServiceParamEnvFile, clitext.ServiceFlagEnvFile, false)
	if sub == serviceCmdInstall {
		return leaf.ValueParam(ServiceParamCmd, clitext.ServiceFlagCmd, false)
	}
	return leaf
}
