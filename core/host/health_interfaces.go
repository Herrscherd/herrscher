package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"
)

func uiInterfaceProbes(inputs healthInputs) []health.Probe {
	if inputs.interfaces == nil {
		return nil
	}
	rejected := inputs.interfaces()
	probes := make([]health.Probe, 0, len(rejected))
	for index := range rejected {
		probes = append(probes, uiInterfaceProbe(rejected[index]))
	}
	return probes
}

func uiInterfaceProbe(rejection uiRejection) health.Probe {
	return health.Probe{
		Check: health.Check{Group: health.GroupInterfaces, Name: rejection.kind},
		Run:   reportRun(contracts.ProbeReport{State: contracts.HealthDegraded, Detail: contracts.Notice{Code: rejection.code}}),
	}
}
