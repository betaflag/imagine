package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/betaflag/imagine/internal/config"
	"github.com/betaflag/imagine/internal/gemini"
)

const genExample = `  imagine gen "a cat wearing a top hat"
  imagine gen "wide mountain landscape" --aspect 16:9 --size 4K -o hero.png
  imagine gen "app icon, flat design" --model gemini-3.1-flash-image --json
  cat prompt.txt | imagine gen -`

func newGenCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   `gen "<prompt>"`,
		Short: "Generate an image from a text prompt",
		Long: `Generate an image from a text prompt.

Pass "-" as the prompt to read it from stdin. With --json, the result
(including the absolute output path) is printed to stdout as a single JSON
object; all progress goes to stderr.`,
		Example: genExample,
		Args:    cobra.MinimumNArgs(1),
		RunE:    runGen,
	}
	addGenFlags(cmd)
	return cmd
}

func addGenFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringP("model", "m", "", `model ID (default from config, else `+gemini.DefaultModelID+`)`)
	f.StringP("aspect", "a", "", `aspect ratio, e.g. 16:9 (see: imagine models)`)
	f.StringP("size", "s", "", `image size, e.g. 1K, 2K, 4K (see: imagine models)`)
	f.StringP("output", "o", "", `output file (default: derived from the prompt)`)
	f.Bool("json", false, `print the result as JSON on stdout`)
}

// generator is the slice of the Gemini client that gen needs; tests swap
// newGenerator to cover runGen without real API calls.
type generator interface {
	Generate(ctx context.Context, req gemini.Request) (*gemini.Result, error)
}

var newGenerator = func(apiKey string) generator { return gemini.NewClient(apiKey) }

type genResult struct {
	Output      string `json:"output"`
	Model       string `json:"model"`
	AspectRatio string `json:"aspect_ratio,omitempty"`
	Size        string `json:"size,omitempty"`
	MIMEType    string `json:"mime_type"`
	Text        string `json:"text,omitempty"`
}

func runGen(cmd *cobra.Command, args []string) error {
	prompt, err := resolvePrompt(cmd, args)
	if err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	flags := cmd.Flags()
	modelID, _ := flags.GetString("model")
	aspect, _ := flags.GetString("aspect")
	size, _ := flags.GetString("size")
	output, _ := flags.GetString("output")
	asJSON, _ := flags.GetBool("json")

	if modelID == "" {
		modelID = cfg.DefaultModel
	}
	if modelID == "" {
		modelID = gemini.DefaultModelID
	}
	model, ok := gemini.ModelByID(modelID)
	if !ok {
		return fmt.Errorf("unknown model %q\nAvailable models: %s\nRun 'imagine models' for details",
			modelID, strings.Join(gemini.ModelIDs(), ", "))
	}
	if aspect != "" && !slices.Contains(model.AspectRatios, aspect) {
		return fmt.Errorf("invalid aspect ratio %q for %s\nValid values: %s",
			aspect, model.ID, strings.Join(model.AspectRatios, ", "))
	}
	if size != "" && !slices.Contains(model.Sizes, size) {
		return fmt.Errorf("invalid size %q for %s\nValid values: %s",
			size, model.ID, strings.Join(model.Sizes, ", "))
	}

	key, _ := cfg.ResolveAPIKey()
	if key == "" {
		return &exitError{code: ExitAuth, err: fmt.Errorf(
			"no API key found\nSet $%s, or run: imagine auth login", config.EnvGeminiAPIKey)}
	}

	stderr := cmd.ErrOrStderr()
	fmt.Fprintf(stderr, "Generating with %s", modelID)
	if aspect != "" {
		fmt.Fprintf(stderr, ", aspect %s", aspect)
	}
	if size != "" {
		fmt.Fprintf(stderr, ", size %s", size)
	}
	fmt.Fprintln(stderr, "…")

	res, err := newGenerator(key).Generate(cmd.Context(), gemini.Request{
		Model:       modelID,
		Prompt:      prompt,
		AspectRatio: aspect,
		Size:        size,
	})
	if err != nil {
		return classify(err)
	}

	if output == "" {
		output = defaultOutput(prompt, extForMIME(res.MIMEType))
	}
	if err := os.WriteFile(output, res.Image, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", output, err)
	}

	if asJSON {
		abs, err := filepath.Abs(output)
		if err != nil {
			abs = output
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(genResult{
			Output:      abs,
			Model:       modelID,
			AspectRatio: aspect,
			Size:        size,
			MIMEType:    res.MIMEType,
			Text:        strings.TrimSpace(res.Text),
		})
	}
	if text := strings.TrimSpace(res.Text); text != "" {
		fmt.Fprintln(stderr, text)
	}
	// The bare path on stdout makes $(imagine gen ...) usable in scripts.
	fmt.Fprintln(cmd.OutOrStdout(), output)
	return nil
}

func resolvePrompt(cmd *cobra.Command, args []string) (string, error) {
	prompt := strings.TrimSpace(strings.Join(args, " "))
	if prompt == "-" {
		data, err := io.ReadAll(cmd.InOrStdin())
		if err != nil {
			return "", fmt.Errorf("reading prompt from stdin: %w", err)
		}
		prompt = strings.TrimSpace(string(data))
	}
	if prompt == "" {
		return "", errors.New("prompt is empty")
	}
	return prompt, nil
}

// classify maps Gemini client errors to documented exit codes.
func classify(err error) error {
	if gemini.IsAuthError(err) {
		return &exitError{code: ExitAuth, err: err}
	}
	return &exitError{code: ExitAPI, err: err}
}

func extForMIME(mimeType string) string {
	switch mimeType {
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	default:
		return ".png"
	}
}

// defaultOutput derives a filename like "a-cat-in-a-hat.png" from the prompt,
// appending -2, -3, … rather than overwriting an existing file.
func defaultOutput(prompt, ext string) string {
	slug := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			return r
		case r >= 'A' && r <= 'Z':
			return r + ('a' - 'A')
		default:
			return '-'
		}
	}, prompt)
	for strings.Contains(slug, "--") {
		slug = strings.ReplaceAll(slug, "--", "-")
	}
	slug = strings.Trim(slug, "-")
	if len(slug) > 60 {
		slug = strings.Trim(slug[:60], "-")
	}
	if slug == "" {
		slug = "image"
	}

	name := slug + ext
	for i := 2; ; i++ {
		if _, err := os.Stat(name); os.IsNotExist(err) {
			return name
		}
		name = fmt.Sprintf("%s-%d%s", slug, i, ext)
	}
}
