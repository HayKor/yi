package cli

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/HayKor/yi/internal/domain"
)

// newListCommand builds `yi list`: it reads tasks strictly from the
// local Kanban.md and notes index (offline, no provider or token
// required), optionally filtering by status key, and prints a table or
// JSON array.
func newListCommand(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List tasks from the local Kanban board",
		Args:  asUsageError(cobra.NoArgs),
	}
	status := cmd.Flags().String("status", "", "filter by status key")
	asJSON := cmd.Flags().Bool("json", false, "output as JSON")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		return runList(cmd, d, *status, *asJSON)
	}
	return cmd
}

func runList(cmd *cobra.Command, d Deps, statusFlag string, asJSON bool) error {
	flagProject, _ := cmd.Flags().GetString("project")
	p, err := loadLocalProject(d, flagProject)
	if err != nil {
		return err
	}

	var filter domain.StatusKey
	if statusFlag != "" {
		filter = domain.StatusKey(statusFlag)
		if _, ok := p.cfg.Status(filter); !ok {
			return fmt.Errorf("unknown status %q", statusFlag)
		}
	}

	items := make([]taskJSON, 0)
	for _, c := range p.board.Cards() {
		if filter != "" && c.Status != filter {
			continue
		}
		items = append(items, buildTaskJSON(p, c))
	}

	if asJSON {
		return writeJSON(d.Stdout, items)
	}

	if len(items) == 0 {
		fmt.Fprintln(d.Stdout, "(no tasks)")
		return nil
	}

	tw := tabwriter.NewWriter(d.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Issue\tStatus\tTitle")
	for _, it := range items {
		idStr := "-"
		if it.ID != nil {
			idStr = fmt.Sprintf("#%d", *it.ID)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", idStr, it.Heading, it.Title)
	}
	return tw.Flush()
}
