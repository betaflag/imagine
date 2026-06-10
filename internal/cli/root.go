// Package cli implements the imagine command tree.
package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// Process exit codes, documented in --help and the README so scripts and
// agents can branch on them.
const (
	ExitOK    = 0
	ExitUsage = 1
	ExitAuth  = 2
	ExitAPI   = 3
)

const rootLong = `imagine generates images from text prompts using Google's Gemini API
(the Nano Banana model family).

Authentication (checked in order):
  1. $IMAGINE_API_KEY
  2. $GEMINI_API_KEY
  3. api_key in the config file (set it with: imagine auth login)

Config file: ~/.config/imagine/config.toml (respects $XDG_CONFIG_HOME)

Exit codes:
  0  success
  1  usage, validation, or other error
  2  authentication error
  3  API or network error

Pass --json to gen or models for machine-readable output on stdout.
Progress and diagnostics always go to stderr.`

const rootExample = `  imagine "a cat wearing a top hat"
  imagine "wide mountain landscape" --aspect 16:9 --size 4K -o hero.png
  imagine gen "product mockup" --model gemini-3.1-flash-image --json
  imagine models
  imagine auth login`

// Execute runs the CLI and returns the process exit code.
func Execute(version string) int {
	return run(newRootCmd(version))
}

func run(cmd *cobra.Command) int {
	if err := cmd.Execute(); err != nil {
		var ee *exitError
		if errors.As(err, &ee) {
			return ee.code
		}
		return ExitUsage
	}
	return ExitOK
}

func newRootCmd(version string) *cobra.Command {
	cmd := &cobra.Command{
		Use:     `imagine "<prompt>"`,
		Short:   "Generate images from the command line with Google Gemini",
		Long:    rootLong,
		Example: rootExample,
		Args:    cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			if err := guardTypoSubcommand(cmd, args); err != nil {
				return err
			}
			return runGen(cmd, args)
		},
		Version:      version,
		SilenceUsage: true,
	}
	addGenFlags(cmd)
	cmd.AddCommand(newGenCmd(), newModelsCmd(), newAuthCmd(), newConfigCmd())
	return cmd
}

// exitError carries a specific process exit code through cobra's error path.
type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string { return e.err.Error() }
func (e *exitError) Unwrap() error { return e.err }

// guardTypoSubcommand stops a mistyped subcommand ("imagine modls") from
// being treated as a prompt and silently spending API quota. Single words
// near a subcommand name are rejected; "imagine gen <word>" bypasses this.
func guardTypoSubcommand(cmd *cobra.Command, args []string) error {
	if len(args) != 1 || strings.ContainsRune(args[0], ' ') {
		return nil
	}
	word := strings.ToLower(args[0])
	for _, sub := range cmd.Commands() {
		if levenshtein(word, sub.Name()) <= 2 {
			return fmt.Errorf("unknown command %q — did you mean %q?\nTo use it as a prompt instead, run: imagine gen %q",
				args[0], sub.Name(), args[0])
		}
	}
	return nil
}

func levenshtein(a, b string) int {
	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}
