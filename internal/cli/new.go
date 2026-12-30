package cli

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/HayKor/yi/internal/branch"
	"github.com/HayKor/yi/internal/domain"
	"github.com/HayKor/yi/internal/kanban"
	"github.com/HayKor/yi/internal/provider"
	"github.com/HayKor/yi/internal/reconcile"
)

// newNewCommand builds the `yi new` command: it creates a remote
// issue and then the matching board card (plus its task note, always)
// in one step, without asking for confirmation (the command itself is
// the explicit request). See spec §6.7.
func newNewCommand(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "new <title>",
		Short: "Create a new issue and board card",
		Args:  asUsageError(cobra.ExactArgs(1)),
	}
	status := cmd.Flags().String("status", "", "status key to create the issue in (default: defaultStatus)")
	body := cmd.Flags().String("body", "", "issue body")
	var labels []string
	cmd.Flags().StringArrayVarP(&labels, "label", "l", nil, "additional issue label (repeatable)")
	asJSON := cmd.Flags().Bool("json", false, "output as JSON")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		return runNew(cmd, d, args[0], *status, *body, labels, *asJSON)
	}
	return cmd
}

func mergeLabels(base, extra []string) []string {
	seen := make(map[string]bool, len(base)+len(extra))
	var out []string
	for _, list := range [][]string{base, extra} {
		for _, raw := range list {
			l := strings.TrimSpace(raw)
			if l == "" {
				continue
			}
			key := strings.ToLower(l)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, l)
		}
	}
	return out
}

func runNew(cmd *cobra.Command, d Deps, titleArg, statusFlag, body string, extraLabels []string, asJSON bool) error {
	title := strings.TrimSpace(titleArg)
	if title == "" {
		return usageError{fmt.Errorf("title must not be empty")}
	}

	ctx := cmd.Context()
	flagProject, _ := cmd.Flags().GetString("project")

	p, err := loadLocalProject(d, flagProject)
	if err != nil {
		return err
	}

	statusKey := p.cfg.DefaultStatus
	if statusFlag != "" {
		statusKey = domain.StatusKey(statusFlag)
	}
	st, ok := p.cfg.Status(statusKey)
	if !ok {
		return fmt.Errorf("unknown status %q", statusKey)
	}

	prov, err := connectProvider(ctx, d, p.cfg)
	if err != nil {
		return err
	}
	p.prov = prov

	labels := mergeLabels(reconcile.CreateLabels(st), extraLabels)

	// Create the issue before touching the board: if the tracker call
	// fails, nothing is written locally, so there's no id-less card
	// left behind for the next push to turn into a duplicate issue.
	issue, err := p.prov.CreateIssue(ctx, provider.NewIssue{Title: title, Body: body, Labels: labels})
	if err != nil {
		return err
	}
	id := issue.ID

	// Close it for a CloseIssue column. A failure doesn't stop the card
	// from being added: the issue exists, so the board must record it
	// (a later push finishes the job).
	var closeErr error
	if upd, ok := reconcile.RemoteUpdateFor(p.cfg, issue, statusKey); ok {
		if _, err := p.prov.UpdateIssue(ctx, id, upd); err != nil {
			closeErr = fmt.Errorf("#%d was created but it was not closed (run yi push to fix it): %w", id, err)
		}
	}

	plan := reconcile.Plan{Changes: []reconcile.Change{
		reconcile.AddCard{Issue: issue, To: statusKey, WithNote: true, Body: body},
	}}
	if err := p.applier(io.Discard).Apply(ctx, plan); err != nil {
		advice := "run yi pull to add it"
		if st.CloseIssue && closeErr == nil {
			// pull never adds a card for a closed issue: say exactly
			// which line to add by hand.
			advice = fmt.Sprintf("add this line under %q: %s", "## "+st.Heading, manualCardLine(title, id))
		}
		return errors.Join(fmt.Errorf("#%d %s was created, but adding its card failed (%s): %w", id, issue.URL, advice, err), closeErr)
	}

	notePath, ok := p.store.Resolve(p.index, id, "")
	if !ok {
		return fmt.Errorf("note for #%d not found after creation", id)
	}

	if asJSON {
		if err := writeJSON(d.Stdout, newResultJSON{
			ID:       id,
			Title:    title,
			Status:   string(statusKey),
			Heading:  st.Heading,
			URL:      issue.URL,
			NotePath: notePath,
			Slug:     branch.Slug(title),
		}); err != nil {
			return err
		}
		return closeErr
	}

	relPath, err := filepath.Rel(p.cfg.Dir, notePath)
	if err != nil {
		relPath = notePath
	}

	fmt.Fprintf(d.Stdout, "✓ Created #%d %s\n", id, issue.URL)
	fmt.Fprintf(d.Stdout, "✓ Note %s\n", filepath.ToSlash(relPath))
	return closeErr
}

// manualCardLine is the plain, checked card line for a closed issue,
// with the title as yi would write it on a card (no metadata tokens).
func manualCardLine(title string, id int) string {
	if t := kanban.StripMeta(title); t != "" {
		title = t
	}
	return kanban.FormatCard(true, title, "", id)
}
