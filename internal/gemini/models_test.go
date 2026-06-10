package gemini

import (
	"slices"
	"testing"
)

func TestDefaultModelExists(t *testing.T) {
	if _, ok := ModelByID(DefaultModelID); !ok {
		t.Fatalf("DefaultModelID %q is not in Models", DefaultModelID)
	}
}

func TestModelByIDUnknown(t *testing.T) {
	if _, ok := ModelByID("no-such-model"); ok {
		t.Error("ModelByID returned ok for an unknown ID")
	}
}

func TestEveryModelHasCapabilities(t *testing.T) {
	for _, m := range Models {
		if m.ID == "" || m.Name == "" || m.Description == "" {
			t.Errorf("model %+v has empty metadata", m)
		}
		if len(m.AspectRatios) == 0 || len(m.Sizes) == 0 {
			t.Errorf("model %s has empty capability lists", m.ID)
		}
		if !slices.Contains(m.Sizes, "1K") {
			t.Errorf("model %s does not list the baseline 1K size", m.ID)
		}
	}
}

func TestModelIDsMatchesModels(t *testing.T) {
	ids := ModelIDs()
	if len(ids) != len(Models) {
		t.Fatalf("ModelIDs() has %d entries, Models has %d", len(ids), len(Models))
	}
	if ids[0] != DefaultModelID {
		t.Errorf("first model ID = %q, want default %q", ids[0], DefaultModelID)
	}
}
