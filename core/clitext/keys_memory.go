package clitext

// Keys of the memory failures.
const (
	MemoryUnknownKind = "cli.memory.unknown_kind"
	MemoryNotFound    = "cli.memory.not_found"
	MemoryWrap        = "cli.memory.wrap"
)

func memoryKeys() map[Key][]string {
	return map[Key][]string{
		MemoryUnknownKind: {ParamKind},
		MemoryNotFound:    nil,
		MemoryWrap:        nil,
	}
}
