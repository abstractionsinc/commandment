package conformance

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestProcessDefaultsRespectExplicitInputAndExpire(t *testing.T) {
	t.Parallel()
	executable := buildProcessFixture(t, "./testdata/processhost", "processhost")
	data := runProcessHost(t, executable, t.TempDir(), "defaults")
	var got struct {
		Outputs []string `json:"outputs"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode defaults fact: %v", err)
	}
	want := []string{"wide", "wide", "yaml", ""}
	if !slices.Equal(got.Outputs, want) {
		t.Fatalf("output=%q, want %q", got.Outputs, want)
	}
}
