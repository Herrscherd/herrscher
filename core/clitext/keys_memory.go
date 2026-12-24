package clitext

// Keys of the memory failures.
const (
	MemoryUnknownKind = "cli.memory.unknown_kind"
	MemoryWrap        = "cli.memory.wrap"
)

func memoryKeys() map[Key][]string {
	return map[Key][]string{
		MemoryUnknownKind: {ParamKind},
		MemoryWrap:        nil,
	}
}
