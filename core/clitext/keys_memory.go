package clitext

// Keys of the memory failures.
const (
	MemoryWrap = "cli.memory.wrap"
)

func memoryKeys() map[Key][]string {
	return map[Key][]string{
		MemoryWrap: nil,
	}
}
