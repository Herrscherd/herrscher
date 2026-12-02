package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func benchmarkEngine(b *testing.B, count int) *Engine {
	b.Helper()
	root := b.TempDir()
	for i := range count {
		name := fmt.Sprintf("skill-%04d", i)
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatal(err)
		}
		content := "---\nname: " + name + "\ndescription: kubernetes notes about rollout number " + name + "\n---\nX\n"
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	e := NewEngine([]string{root})
	e.SetBudget(Budget{})
	half := len(e.Menu("rollout kubernetes", testNotices{})) / 8
	e.SetBudget(Budget{Menu: half})
	return e
}

func BenchmarkSelectMenu(b *testing.B) {
	for _, count := range []int{10, 100, 1000} {
		b.Run(fmt.Sprintf("skills=%d", count), func(b *testing.B) {
			e := benchmarkEngine(b, count)
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				e.selectMenu("rollout kubernetes", testNotices{})
			}
		})
	}
}
