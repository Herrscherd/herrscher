//go:build !linux

package supervisor

type noMemoryWatch struct{}

func defaultMemoryWatch() memoryWatch {
	return noMemoryWatch{}
}

func (noMemoryWatch) watch(int) (func() (memoryCounters, bool), bool) {
	return nil, false
}
