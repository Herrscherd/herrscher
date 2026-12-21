package supervisor

type memoryCounters struct {
	oomKills uint64
	limit    uint64
	bounded  bool
}

type memoryWatch interface {
	watch(pid int) (func() (memoryCounters, bool), bool)
}
