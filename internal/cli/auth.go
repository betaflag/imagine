package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/betaflag/imagine/internal/config"
	"github.com/betaflag/imagine/internal/gemini"
)

func newAuthCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Manage API key authentication",
	}
	cmd.AddCommand(newAuthLoginCmd(), newAuthStatusCmd())
	return cmd
}

func newAuthLoginCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Verify and save a Gemini API key to the config file",
		Long: `Verify a Gemini API key against the API and save it to the config file.

The key is read from --key, from stdin when piped, or from an interactive
hidden prompt. Get a key at https://aistudio.google.com/apikey`,
		Example: `  imagine auth login
  imagine auth login --key YOUR_KEY
  echo "$MY_KEY" | imagine auth login`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			key, _ := cmd.Flags().GetString("key")
			if key == "" {
				var err error
				key, err = readKey(cmd)
				if err != nil {
					return err
				}
			}
			key = strings.TrimSpace(key)
			if key == "" {
				return &exitError{code: ExitAuth, err: fmt.Errorf("no API key provided")}
			}

			if err := gemini.NewClient(key).Verify(cmd.Context()); err != nil {
				return classify(fmt.Errorf("API key verification failed: %w", err))
			}

			cfg, err := config.Load()
			if err != nil {
				return err
			}
			cfg.APIKey = key
			if err := config.Save(cfg); err != nil {
				return err
			}
			path, _ := config.Path()
			fmt.Fprintf(cmd.ErrOrStderr(), "API key verified and saved to %s\n", path)
			return nil
		},
	}
	cmd.Flags().String("key", "", "API key (avoids the interactive prompt)")
	return cmd
}

func readKey(cmd *cobra.Command) (string, error) {
	stdin, isFile := cmd.InOrStdin().(*os.File)
	if isFile && term.IsTerminal(int(stdin.Fd())) {
		fmt.Fprint(cmd.ErrOrStderr(), "Paste your Gemini API key (input hidden): ")
		key, err := term.ReadPassword(int(stdin.Fd()))
		fmt.Fprintln(cmd.ErrOrStderr())
		if err != nil {
			return "", fmt.Errorf("reading key: %w", err)
		}
		return string(key), nil
	}
	scanner := bufio.NewScanner(cmd.InOrStdin())
	if !scanner.Scan() {
		return "", fmt.Errorf("reading key from stdin: %w", scanner.Err())
	}
	return scanner.Text(), nil
}

func newAuthStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show which API key is active and verify it against the API",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			key, source := cfg.ResolveAPIKey()
			if key == "" {
				return &exitError{code: ExitAuth, err: fmt.Errorf(
					"not authenticated\nSet $%s, or run: imagine auth login", config.EnvGeminiAPIKey)}
			}
			if err := gemini.NewClient(key).Verify(cmd.Context()); err != nil {
				return classify(fmt.Errorf("API key (from %s) was rejected: %w", source, err))
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Authenticated with key …%s from %s\n", tail(key, 4), source)
			return nil
		},
	}
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
