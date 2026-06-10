package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPathRespectsXDGConfigHome(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg")
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join("/tmp/xdg", "imagine", "config.toml")
	if path != want {
		t.Errorf("Path() = %q, want %q", path, want)
	}
}

func TestPathDefaultsToDotConfig(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	want := filepath.Join(home, ".config", "imagine", "config.toml")
	if path != want {
		t.Errorf("Path() = %q, want %q", path, want)
	}
}

func TestLoadMissingFileReturnsZeroConfig(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() with no config file: %v", err)
	}
	if cfg != (Config{}) {
		t.Errorf("Load() = %+v, want zero config", cfg)
	}
}

func TestLoadMalformedFileFails(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "imagine", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not [valid toml"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Error("Load() with malformed TOML succeeded, want error")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	want := Config{APIKey: "test-key-123", DefaultModel: "gemini-3-pro-image"}
	if err := Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("round trip = %+v, want %+v", got, want)
	}
}

func TestSaveSetsRestrictivePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions only")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := Save(Config{APIKey: "secret"}); err != nil {
		t.Fatal(err)
	}
	path, _ := Path()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("config file permissions = %o, want 600", perm)
	}
}

func TestSaveTightensLoosePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions only")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "imagine", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Save(Config{APIKey: "secret"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("pre-existing 0644 file kept permissions %o after Save, want 600", perm)
	}
}

func TestResolveAPIKeyPrecedence(t *testing.T) {
	tests := []struct {
		name       string
		imagineEnv string
		geminiEnv  string
		cfgKey     string
		wantKey    string
		wantSource APIKeySource
	}{
		{"imagine env wins over all", "from-imagine", "from-gemini", "from-config", "from-imagine", SourceEnv},
		{"gemini env wins over config", "", "from-gemini", "from-config", "from-gemini", SourceGeminiEnv},
		{"config file as fallback", "", "", "from-config", "from-config", SourceConfig},
		{"nothing set", "", "", "", "", SourceNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(EnvAPIKey, tt.imagineEnv)
			t.Setenv(EnvGeminiAPIKey, tt.geminiEnv)
			key, source := Config{APIKey: tt.cfgKey}.ResolveAPIKey()
			if key != tt.wantKey || source != tt.wantSource {
				t.Errorf("ResolveAPIKey() = (%q, %q), want (%q, %q)", key, source, tt.wantKey, tt.wantSource)
			}
		})
	}
}
