package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/HayKor/yi/internal/domain"
	"github.com/HayKor/yi/internal/provider"
	"github.com/HayKor/yi/internal/reconcile"
)

// newMoveCommand builds `yi move <id> <status>`: it moves an issue to
// a configured status both locally and remotely (adding its card and
// note if absent from the board) without touching git branches.
func newMoveCommand(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "move <id> <status>",
		Short: "Move an issue to a status locally and remotely without touching git",
		Args:  asUsageError(cobra.ExactArgs(2)),
	}
	asJSON := cmd.Flags().Bool("json", false, "output as JSON")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		return runMove(cmd, d, args[0], args[1], *asJSON)
	}
	return cmd
}

func runMove(cmd *cobra.Command, d Deps, idArg, statusArg string, asJSON bool) error {
	id, err := domain.ParseIssueID(idArg)
	if err != nil {
		return usageError{err}
	}

	ctx := cmd.Context()
	flagProject, _ := cmd.Flags().GetString("project")

	p, err := loadLocalProject(d, flagProject)
	if err != nil {
		return err
	}

	target := domain.StatusKey(statusArg)
	targetSt, ok := p.cfg.Status(target)
	if !ok {
		return fmt.Errorf("unknown status %q", statusArg)
	}

	prov, err := connectProvider(ctx, d, p.cfg)
	if err != nil {
		return err
	}
	p.prov = prov

	issue, err := p.prov.GetIssue(ctx, id)
	if err != nil {
		if errors.Is(err, provider.ErrNotFound) {
			return fmt.Errorf("#%d not found", id)
		}
		return err
	}

	card := p.board.Find(id)
	var changes []reconcile.Change
	boardChanged := false
	switch {
	case card == nil:
		changes = append(changes, reconcile.AddCard{Issue: issue, To: target, WithNote: true})
	case card.Status != target:
		changes = append(changes, reconcile.MoveCard{Card: card, From: card.Status, To: target})
	case targetSt.CloseIssue && !card.Checked:
		p.board.SetChecked(card, true)
		boardChanged = true
	}

	from, _ := p.cfg.StatusOf(issue)
	upd, remoteOK := reconcile.RemoteUpdateFor(p.cfg, issue, target)
	if remoteOK {
		changes = append(changes, reconcile.SetStatus{ID: id, From: from, To: target, Update: upd})
	}

	if len(changes) > 0 || boardChanged {
		if err := p.applier(io.Discard).Apply(ctx, reconcile.Plan{Changes: changes}); err != nil {
			return err
		}
	}

	link := ""
	if card = p.board.Find(id); card != nil {
		link = card.Link
	}
	notePath, _ := p.store.Resolve(p.index, id, link)

	if asJSON {
		return writeJSON(d.Stdout, moveResultJSON{
			ID:       id,
			Title:    issue.Title,
			Status:   string(target),
			Heading:  targetSt.Heading,
			URL:      issue.URL,
			NotePath: notePath,
		})
	}

	fmt.Fprintf(d.Stdout, "✓ #%d moved to %s\n", id, targetSt.Heading)
	switch {
	case !remoteOK:
		fmt.Fprintln(d.Stdout, "✓ Remote issue already up to date")
	case upd.State != nil && *upd.State == domain.IssueClosed:
		fmt.Fprintln(d.Stdout, "✓ Remote issue closed")
	default:
		fmt.Fprintln(d.Stdout, "✓ Remote issue updated")
	}
	return nil
}
