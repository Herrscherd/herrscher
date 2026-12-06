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
	if want := []string{"read_file", "write_file"}; !slices.Equal(result.ToolNames, want) {
		t.Fatalf("ToolNames = %v, want %v", result.ToolNames, want)
	}
	if result.Tools != 3 || !result.Measured {
		t.Fatalf("Tools = %d, Measured = %v, want 3 measured tools", result.Tools, result.Measured)
	}
}
