package manager

import (
	"bytes"
	"encoding/json"
	"testing"
)

func sameJSON(t *testing.T, got, want any) bool {
	t.Helper()
	gotRaw, gotErr := json.Marshal(got)
	wantRaw, wantErr := json.Marshal(want)
	if gotErr != nil || wantErr != nil {
		t.Fatalf("encode for comparison: %v, %v", gotErr, wantErr)
	}
	return bytes.Equal(gotRaw, wantRaw)
}
