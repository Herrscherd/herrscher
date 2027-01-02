package mcpweight

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestFillWeightKeepsTheNameOfEachTool(t *testing.T) {
	tools := []json.RawMessage{
		json.RawMessage(`{"name":"read_file","description":"reads"}`),
		json.RawMessage(`{"name":"write_file"}`),
		json.RawMessage(`{"description":"nameless"}`),
	}
	var result Result
	fillWeight(&result, tools)
	var names []string
	for _, info := range result.ToolInfos {
		names = append(names, info.Name)
	}
	if want := []string{"read_file", "write_file"}; !slices.Equal(names, want) {
		t.Fatalf("tool names = %v, want %v", names, want)
	}
	if result.Tools != 3 || !result.Measured {
		t.Fatalf("Tools = %d, Measured = %v, want 3 measured tools", result.Tools, result.Measured)
	}
}
