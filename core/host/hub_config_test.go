package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHubConfigRefusesAContextDeltaThatIsNotABoolean(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"contextDelta": {"enabled": "yes"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := loadHubConfig(newHostMessages(), path)
	if err == nil {
		t.Fatal("loadHubConfig accepted a contextDelta.enabled that is not a boolean")
	}
	text := err.Error()
	if !strings.Contains(text, "contextDelta.enabled") || !strings.Contains(text, `"yes"`) {
		t.Fatalf("error = %q, want the key and the value received named", text)
	}
}
