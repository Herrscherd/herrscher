package warntest

import (
	"runtime"
	"strings"
)

const (
	firstStackBytes = 1 << 20
	stackGrowth     = 2
)

// GoroutinesCreatedIn counts the goroutines that code in one of files started.
func GoroutinesCreatedIn(files ...string) int {
	buf := make([]byte, firstStackBytes)
	for {
		written := runtime.Stack(buf, true)
		if written < len(buf) {
			buf = buf[:written]
			break
		}
		buf = make([]byte, stackGrowth*len(buf))
	}
	count := 0
	for block := range strings.SplitSeq(string(buf), "\n\n") {
		if createdInAny(block, files) {
			count++
		}
	}
	return count
}

func createdInAny(block string, files []string) bool {
	lines := strings.Split(block, "\n")
	for idx, line := range lines {
		if !strings.HasPrefix(line, "created by ") || idx+1 >= len(lines) {
			continue
		}
		for _, file := range files {
			if strings.Contains(lines[idx+1], "/"+file+":") {
				return true
			}
		}
	}
	return false
}
