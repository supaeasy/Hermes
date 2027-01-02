package api

import (
	"encoding/json"
	"os"
	"testing"
)

// The web interface takes its version from there.
func TestVersion(t *testing.T) {
	data, err := os.ReadFile("../../../frontend/package.json")
	if err != nil {
		t.Fatal(err)
	}

	var frontend struct {
		Version string `json:"version"`
	}

	if err := json.Unmarshal(data, &frontend); err != nil || frontend.Version != version {
		t.Fatalf("server %s, web interface %s, %v", version, frontend.Version, err)
	}
}
