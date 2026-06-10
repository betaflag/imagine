package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/betaflag/imagine/internal/gemini"
)

type fakeGenerator func(ctx context.Context, req gemini.Request) (*gemini.Result, error)

func (f fakeGenerator) Generate(ctx context.Context, req gemini.Request) (*gemini.Result, error) {
	return f(ctx, req)
}

func stubGenerator(t *testing.T, fn fakeGenerator) {
	t.Helper()
	orig := newGenerator
	newGenerator = func(string) generator { return fn }
	t.Cleanup(func() { newGenerator = orig })
}

// execute runs the root command with args and returns combined output and
// the exit code derived from the returned error.
func execute(t *testing.T, args ...string) (string, int) {
	t.Helper()
	cmd := newRootCmd("test")
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	code := ExitOK
	if err != nil {
		buf.WriteString(err.Error())
		code = ExitUsage
		var ee *exitError
		if errors.As(err, &ee) {
			code = ee.code
		}
	}
	return buf.String(), code
}

func isolateConfig(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("IMAGINE_API_KEY", "")
	t.Setenv("GEMINI_API_KEY", "")
}

func TestBareInvocationShowsHelp(t *testing.T) {
	out, code := execute(t)
	if code != ExitOK || !strings.Contains(out, "Exit codes") {
		t.Errorf("bare invocation: code=%d, output=%q", code, out)
	}
}

func TestGenRejectsUnknownModel(t *testing.T) {
	isolateConfig(t)
	out, code := execute(t, "gen", "a cat", "--model", "bogus")
	if code != ExitUsage {
		t.Errorf("exit code = %d, want %d", code, ExitUsage)
	}
	if !strings.Contains(out, "gemini-3-pro-image") {
		t.Errorf("error does not enumerate available models: %q", out)
	}
}

func TestGenRejectsInvalidAspectRatio(t *testing.T) {
	isolateConfig(t)
	out, code := execute(t, "gen", "a cat", "--aspect", "16:10")
	if code != ExitUsage {
		t.Errorf("exit code = %d, want %d", code, ExitUsage)
	}
	if !strings.Contains(out, "16:9") {
		t.Errorf("error does not enumerate valid aspect ratios: %q", out)
	}
}

func TestGenRejectsInvalidSize(t *testing.T) {
	isolateConfig(t)
	out, code := execute(t, "gen", "a cat", "--size", "8K")
	if code != ExitUsage || !strings.Contains(out, "4K") {
		t.Errorf("code=%d, output=%q", code, out)
	}
}

func TestGenSizeValidationIsPerModel(t *testing.T) {
	isolateConfig(t)
	// 512 is only valid on gemini-3.1-flash-image, not on the pro model.
	_, code := execute(t, "gen", "a cat", "--model", "gemini-3-pro-image", "--size", "512")
	if code != ExitUsage {
		t.Errorf("512 on pro model: exit code = %d, want %d", code, ExitUsage)
	}
}

func TestGenWithoutAPIKeyFailsWithAuthCode(t *testing.T) {
	isolateConfig(t)
	out, code := execute(t, "gen", "a cat")
	if code != ExitAuth {
		t.Errorf("exit code = %d, want %d", code, ExitAuth)
	}
	if !strings.Contains(out, "auth login") {
		t.Errorf("error does not point at the fix: %q", out)
	}
}

func TestModelsListsAllModels(t *testing.T) {
	out, code := execute(t, "models")
	if code != ExitOK {
		t.Fatalf("exit code = %d, output=%q", code, out)
	}
	for _, want := range []string{"gemini-3-pro-image", "gemini-3.1-flash-image", "gemini-2.5-flash-image", "(default)", "16:9"} {
		if !strings.Contains(out, want) {
			t.Errorf("models output missing %q:\n%s", want, out)
		}
	}
}

func TestModelsJSON(t *testing.T) {
	out, code := execute(t, "models", "--json")
	if code != ExitOK {
		t.Fatalf("exit code = %d", code)
	}
	for _, want := range []string{`"default":"` + gemini.DefaultModelID + `"`, `"aspect_ratios"`, `"sizes"`, `"description"`} {
		if !strings.Contains(out, want) {
			t.Errorf("models --json missing %s:\n%s", want, out)
		}
	}
}

func TestConfigSetGetDefaultModel(t *testing.T) {
	isolateConfig(t)
	if out, code := execute(t, "config", "set", "default_model", "gemini-3.1-flash-image"); code != ExitOK {
		t.Fatalf("config set failed: code=%d, output=%q", code, out)
	}
	out, code := execute(t, "config", "get", "default_model")
	if code != ExitOK || strings.TrimSpace(out) != "gemini-3.1-flash-image" {
		t.Errorf("config get = %q (code %d)", out, code)
	}
}

func TestConfigSetRejectsUnknownModel(t *testing.T) {
	isolateConfig(t)
	out, code := execute(t, "config", "set", "default_model", "bogus")
	if code != ExitUsage || !strings.Contains(out, "gemini-3-pro-image") {
		t.Errorf("code=%d, output=%q", code, out)
	}
}

func TestConfigSetRejectsAPIKey(t *testing.T) {
	isolateConfig(t)
	out, code := execute(t, "config", "set", "api_key", "secret")
	if code != ExitUsage || !strings.Contains(out, "auth login") {
		t.Errorf("code=%d, output=%q", code, out)
	}
}

func TestGenHappyPathJSON(t *testing.T) {
	isolateConfig(t)
	t.Setenv("GEMINI_API_KEY", "test-key")
	t.Chdir(t.TempDir())

	var got gemini.Request
	stubGenerator(t, func(_ context.Context, req gemini.Request) (*gemini.Result, error) {
		got = req
		return &gemini.Result{Image: []byte("img-bytes"), MIMEType: "image/jpeg", Text: "a note"}, nil
	})

	out, code := execute(t, "gen", "a red cube", "--aspect", "16:9", "--json")
	if code != ExitOK {
		t.Fatalf("exit code = %d, output=%q", code, out)
	}
	if got.Model != gemini.DefaultModelID || got.AspectRatio != "16:9" || got.Prompt != "a red cube" {
		t.Errorf("request sent to API = %+v", got)
	}

	// The JSON object is the only stdout line; progress went to stderr.
	jsonLine := out[strings.Index(out, "{"):]
	var res genResult
	if err := json.Unmarshal([]byte(jsonLine), &res); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, out)
	}
	if !strings.HasSuffix(res.Output, "a-red-cube.jpg") {
		t.Errorf("output path = %q, want slug with .jpg from MIME type", res.Output)
	}
	if res.Model != gemini.DefaultModelID || res.AspectRatio != "16:9" ||
		res.MIMEType != "image/jpeg" || res.Text != "a note" {
		t.Errorf("JSON result = %+v", res)
	}
	data, err := os.ReadFile(res.Output)
	if err != nil || string(data) != "img-bytes" {
		t.Errorf("written file = %q, %v", data, err)
	}
}

func TestGenHappyPathPrintsPathOnStdout(t *testing.T) {
	isolateConfig(t)
	t.Setenv("GEMINI_API_KEY", "test-key")
	t.Chdir(t.TempDir())
	stubGenerator(t, func(context.Context, gemini.Request) (*gemini.Result, error) {
		return &gemini.Result{Image: []byte("x"), MIMEType: "image/png"}, nil
	})

	cmd := newRootCmd("test")
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"gen", "a blue sphere"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "a-blue-sphere.png" {
		t.Errorf("stdout = %q, want bare output path", got)
	}
	if !strings.Contains(stderr.String(), "Generating") {
		t.Errorf("progress missing from stderr: %q", stderr.String())
	}
}

func TestTypoSubcommandGuard(t *testing.T) {
	isolateConfig(t)
	out, code := execute(t, "modls")
	if code != ExitUsage {
		t.Errorf("exit code = %d, want %d", code, ExitUsage)
	}
	if !strings.Contains(out, `"models"`) || !strings.Contains(out, "imagine gen") {
		t.Errorf("guard error missing suggestion and escape hatch: %q", out)
	}
}

func TestBarePromptNotNearSubcommandStillGenerates(t *testing.T) {
	isolateConfig(t)
	// "sunset" is far from every subcommand name, so it proceeds to the
	// auth check (exit 2) rather than being rejected as a typo (exit 1).
	_, code := execute(t, "sunset")
	if code != ExitAuth {
		t.Errorf("exit code = %d, want %d (reached auth check)", code, ExitAuth)
	}
}

func TestDefaultOutputSlug(t *testing.T) {
	t.Chdir(t.TempDir())
	tests := []struct {
		prompt string
		ext    string
		want   string
	}{
		{"A cat wearing a top hat!", ".png", "a-cat-wearing-a-top-hat.png"},
		{"A cat wearing a top hat!", ".jpg", "a-cat-wearing-a-top-hat.jpg"},
		{"---", ".png", "image.png"},
		{strings.Repeat("very long prompt ", 10), ".png", "very-long-prompt-very-long-prompt-very-long-prompt-very-long.png"},
	}
	for _, tt := range tests {
		if got := defaultOutput(tt.prompt, tt.ext); got != tt.want {
			t.Errorf("defaultOutput(%q, %q) = %q, want %q", tt.prompt, tt.ext, got, tt.want)
		}
	}
}

func TestDefaultOutputAvoidsOverwrite(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("a-cat.png", []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := defaultOutput("a cat", ".png"); got != "a-cat-2.png" {
		t.Errorf("defaultOutput with collision = %q, want a-cat-2.png", got)
	}
}
