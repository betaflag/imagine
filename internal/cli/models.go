package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/betaflag/imagine/internal/gemini"
)

func newModelsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "models",
		Short: "List available models and their capabilities",
		Long: `List available models with their descriptions, sizes, and aspect ratios.

With --json, prints {"default": "<model-id>", "models": [...]} where each
model has id, name, description, aspect_ratios, and sizes.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			asJSON, _ := cmd.Flags().GetBool("json")
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(struct {
					Default string         `json:"default"`
					Models  []gemini.Model `json:"models"`
				}{gemini.DefaultModelID, gemini.Models})
			}

			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(w, "MODEL\tNAME\tSIZES\tDESCRIPTION")
			for _, m := range gemini.Models {
				id := m.ID
				if m.ID == gemini.DefaultModelID {
					id += " (default)"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", id, m.Name, strings.Join(m.Sizes, ","), m.Description)
			}
			if err := w.Flush(); err != nil {
				return err
			}
			// Single footer assumes every model shares one ratio list; if a
			// model ever diverges, switch this to a per-model column. The
			// --json output is already per-model.
			fmt.Fprintf(cmd.OutOrStdout(), "\nAspect ratios (all models): %s\n",
				strings.Join(gemini.Models[0].AspectRatios, ", "))
			return nil
		},
	}
	cmd.Flags().Bool("json", false, "print as JSON")
	return cmd
}
