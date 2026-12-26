package fleet

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/runner"
)

const localLimit = 5 * time.Second

// LocalMeasures holds what the daemon machine reports about itself. A measure the machine does not answer stays nil.
type LocalMeasures struct {
	Load            *float64
	Cores           *int
	MemoryBytes     *uint64
	MemoryUsedBytes *uint64
}

// ReadLocal measures the machine the daemon runs on, with the same probes a remote host answers to.
func ReadLocal(ctx context.Context) LocalMeasures {
	return readLocal(ctx, runner.Local{})
}

func readLocal(ctx context.Context, local Runner) LocalMeasures {
	var measures LocalMeasures
	if answered, err := probe(ctx, local, runner.LoadArgv()); err == nil {
		if load, parseErr := runner.ParseLoad(answered); parseErr == nil {
			measures.Load = &load
		}
	}
	if answered, err := probe(ctx, local, runner.ResourcesArgv()); err == nil {
		if resources, parseErr := runner.ParseResources(answered); parseErr == nil {
			cores, total := resources.CPUs, resources.MemoryBytes
			measures.Cores, measures.MemoryBytes = &cores, &total
			measures.MemoryUsedBytes = usedMemory(resources)
		}
	}
	return measures
}

func probe(ctx context.Context, run Runner, argv []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, localLimit)
	defer cancel()
	return capture(ctx, run, argv...)
}

func usedMemory(resources runner.Resources) *uint64 {
	if resources.AvailableBytes == nil || *resources.AvailableBytes > resources.MemoryBytes {
		return nil
	}
	used := resources.MemoryBytes - *resources.AvailableBytes
	return &used
}
