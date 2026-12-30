package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/HayKor/yi/internal/domain"
	"github.com/HayKor/yi/internal/notes"
)

// newShowCommand builds `yi show <id>`: it prints a single task from
// the local Kanban.md and its local task note (offline, no provider or
// token required). With --json it exposes .title, .body, .slug, and
// .notePath for scripts such as `wt-start`.
func newShowCommand(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "show <id>",
		Short: "Show a single task and its local note",
		Args:  asUsageError(cobra.ExactArgs(1)),
	}
	asJSON := cmd.Flags().Bool("json", false, "output as JSON")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		return runShow(cmd, d, args[0], *asJSON)
	}
	return cmd
}

func runShow(cmd *cobra.Command, d Deps, idArg string, asJSON bool) error {
	id, err := domain.ParseIssueID(idArg)
	if err != nil {
		return usageError{err}
	}

	flagProject, _ := cmd.Flags().GetString("project")
	p, err := loadLocalProject(d, flagProject)
	if err != nil {
		return err
	}

	card := p.board.Find(id)
	if card == nil {
		return fmt.Errorf("#%d is not on the board", id)
	}

	detail := taskDetailJSON{
		taskJSON: buildTaskJSON(p, card),
	}
	if detail.NotePath != "" {
		data, err := os.ReadFile(detail.NotePath)
		if err != nil {
			return err
		}
		detail.Body = notes.StripFrontmatter(data)
	}

	if asJSON {
		return writeJSON(d.Stdout, detail)
	}

	fmt.Fprintf(d.Stdout, "#%d %s\n", id, detail.Title)
	fmt.Fprintf(d.Stdout, "Status: %s (%s)\n", detail.Heading, detail.Status)
	if detail.NotePath != "" {
		fmt.Fprintf(d.Stdout, "Note: %s\n", detail.NotePath)
	}
	if detail.URL != "" {
		fmt.Fprintf(d.Stdout, "URL: %s\n", detail.URL)
	}
	if detail.Body != "" {
		fmt.Fprintf(d.Stdout, "\n%s\n", detail.Body)
	}
	return nil
}
