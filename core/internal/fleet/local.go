package fleet

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/runner"
)

// LocalMeasures holds what the daemon machine reports about itself. A measure the machine does not answer stays nil.
type LocalMeasures struct {
	Load            *float64
	Cores           *int
	MemoryBytes     *uint64
	MemoryUsedBytes *uint64
}

// ReadLocal measures the machine the daemon runs on, with the same probes a remote host answers to.
func ReadLocal(ctx context.Context) LocalMeasures {
	var measures LocalMeasures
	local := runner.Local{}
	if answered, err := capture(ctx, local, runner.LoadArgv()...); err == nil {
		if load, parseErr := runner.ParseLoad(answered); parseErr == nil {
			measures.Load = &load
		}
	}
	if answered, err := capture(ctx, local, runner.ResourcesArgv()...); err == nil {
		if resources, parseErr := runner.ParseResources(answered); parseErr == nil {
			cores, total := resources.CPUs, resources.MemoryBytes
			measures.Cores, measures.MemoryBytes = &cores, &total
			measures.MemoryUsedBytes = usedMemory(resources)
		}
	}
	return measures
}

func usedMemory(resources runner.Resources) *uint64 {
	if resources.AvailableBytes == nil || *resources.AvailableBytes > resources.MemoryBytes {
		return nil
	}
	used := resources.MemoryBytes - *resources.AvailableBytes
	return &used
}
