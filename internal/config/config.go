// Package config reads and writes the imagine config file.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

const (
	dirName  = "imagine"
	fileName = "config.toml"
)

// Environment variables checked for an API key, in order of precedence.
const (
	EnvAPIKey       = "IMAGINE_API_KEY"
	EnvGeminiAPIKey = "GEMINI_API_KEY"
)

// Config is the on-disk configuration.
type Config struct {
	APIKey       string `toml:"api_key,omitempty"`
	DefaultModel string `toml:"default_model,omitempty"`
}

// Path returns the config file location: $XDG_CONFIG_HOME/imagine/config.toml,
// defaulting to ~/.config/imagine/config.toml.
func Path() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, dirName, fileName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locating home directory: %w", err)
	}
	return filepath.Join(home, ".config", dirName, fileName), nil
}

// Load reads the config file. A missing file is not an error and returns a
// zero Config.
func Load() (Config, error) {
	path, err := Path()
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Config{}, nil
		}
		return Config{}, fmt.Errorf("reading %s: %w", path, err)
	}
	return cfg, nil
}

// Save writes the config file with 0600 permissions, creating the directory
// if needed.
func Save(cfg Config) error {
	path, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(path), err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	// O_CREATE mode only applies to new files; tighten pre-existing ones too
	// since the file holds an API key.
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return fmt.Errorf("setting permissions on %s: %w", path, err)
	}
	if err := toml.NewEncoder(f).Encode(cfg); err != nil {
		_ = f.Close()
		return fmt.Errorf("encoding %s: %w", path, err)
	}
	// Close errors matter here: they can be the only signal of a failed flush.
	if err := f.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

// APIKeySource identifies where a resolved API key came from.
type APIKeySource string

const (
	SourceEnv       APIKeySource = "$" + EnvAPIKey
	SourceGeminiEnv APIKeySource = "$" + EnvGeminiAPIKey
	SourceConfig    APIKeySource = "config file"
	SourceNone      APIKeySource = "none"
)

// ResolveAPIKey returns the API key and its source. Environment variables
// take precedence over the config file so CI and agent sandboxes can
// override without touching disk.
func (c Config) ResolveAPIKey() (string, APIKeySource) {
	if k := os.Getenv(EnvAPIKey); k != "" {
		return k, SourceEnv
	}
	if k := os.Getenv(EnvGeminiAPIKey); k != "" {
		return k, SourceGeminiEnv
	}
	if c.APIKey != "" {
		return c.APIKey, SourceConfig
	}
	return "", SourceNone
}
