package gemini

// Model describes a Gemini image generation model and its capabilities.
// Valid flag values for gen are derived from this data, so adding a model
// here updates validation, help text, and the models command together.
type Model struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	AspectRatios []string `json:"aspect_ratios"`
	Sizes        []string `json:"sizes"`
}

// DefaultModelID is used when neither --model nor the config file sets one.
// The fast/cheap model is the default; opt into Pro for quality-critical work.
const DefaultModelID = "gemini-3.1-flash-image"

var aspectRatios = []string{
	"1:1", "2:3", "3:2", "3:4", "4:3", "4:5", "5:4",
	"9:16", "16:9", "21:9", "1:4", "4:1", "1:8", "8:1",
}

// Models lists every supported model, default first.
var Models = []Model{
	{
		ID:           "gemini-3.1-flash-image",
		Name:         "Nano Banana 2",
		Description:  "Fast and cost-efficient. High-volume generation and editing; adds 512px output.",
		AspectRatios: aspectRatios,
		Sizes:        []string{"512", "1K", "2K", "4K"},
	},
	{
		ID:           "gemini-3-pro-image",
		Name:         "Nano Banana Pro",
		Description:  "Highest quality. Complex instructions, accurate in-image text, professional assets.",
		AspectRatios: aspectRatios,
		Sizes:        []string{"1K", "2K", "4K"},
	},
	{
		ID:           "gemini-2.5-flash-image",
		Name:         "Nano Banana",
		Description:  "Previous-generation fast model. Speed and efficiency for simple prompts.",
		AspectRatios: aspectRatios,
		Sizes:        []string{"1K", "2K", "4K"},
	},
}

// ModelByID returns the model with the given ID.
func ModelByID(id string) (Model, bool) {
	for _, m := range Models {
		if m.ID == id {
			return m, true
		}
	}
	return Model{}, false
}

// ModelIDs returns the IDs of all supported models, default first.
func ModelIDs() []string {
	ids := make([]string, len(Models))
	for i, m := range Models {
		ids[i] = m.ID
	}
	return ids
}
