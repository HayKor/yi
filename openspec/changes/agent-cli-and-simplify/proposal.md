# Proposal

## Why

`yi` currently carries GitHub Projects (v2) GraphQL machinery and plans for SourceCraft, while lacking local-first read/query commands for AI coding agents. In the target workflow, Obsidian (`Kanban.md` + `Tasks/*.md`) is the local source of truth, and external scripts/skills (`task-triage`, `wt-start`, `herdr`) handle bug/feature classification, git worktrees, and agent sessions. Simplifying `yi` back to pure Issues + Labels and adding offline-capable, JSON-friendly CLI commands makes `yi` a small, reliable bridge between Obsidian, GitHub Issues, and AI agents.

## What Changes

- **BREAKING**: Remove GitHub Projects (v2) integration entirely — `github.project`, `statuses.<key>.projectStatus`, the GraphQL client, `provider.StatusFielder`, `provider.UsesStatusField`, `provider.RequireLabels`, `domain.Issue.HasStatusField`, `domain.Issue.Status`, `domain.Status.ProjectStatus`, `domain.SameStatusName`, and `provider.IssueUpdate.Status`. Status is tracked solely via issue labels, and `statuses.<key>.label` is required again in `.issue-sync.yml` validation.
- Remove SourceCraft references from active documentation and roadmap (`README.md`, `docs/superpowers/specs/2026-10-21-yi-kanban-sync-design.md`, and remove `docs/superpowers/specs/2026-10-23-github-projects-status-design.md`). Keep GitLab documented as a planned future provider.
- Upgrade global project discovery (`$XDG_CONFIG_HOME/yi/` or `~/.config/yi/`) to:
  - Check both `config.yaml` and `config.yml`.
  - Support an explicit `projects:` mapping (`<repo-dir>: <obsidian-project-dir>`) alongside backward compatibility for the existing `projects:` list (matched via each project's `git.repository`).
  - Resolve linked git worktrees back to the main repository root via `git rev-parse --git-common-dir` when `cwd` does not match a registered repo path directly.
- Split project loading in `internal/cli/project.go` into `loadLocalProject` (config + `Kanban.md` + notes index) and provider connection so local read commands run offline without requiring GitHub tokens or network access.
- Add local-first agent CLI commands and JSON outputs:
  - `yi list [--status <key>] [--json]` — offline listing of cards from local `Kanban.md` + notes index.
  - `yi show <id> [--json]` — offline detail view of a single task card including its local note content (frontmatter stripped), exposing `.title`, `.body`, `.slug`, and `.notePath` for direct `wt-start` consumption.
  - `yi move <id> <status> [--json]` — move an issue to a configured status both locally and remotely without touching git branches.
  - `yi new "<title>" [--status <key>] [--body <text>] [--label <name>...] [--json]` — add repeatable `--label` / `-l`, seed the newly created task note's `## Context` section with `--body` when non-empty, and support `--json`.
  - Add `--json` output to `yi start` and `yi done`.

## Capabilities

### New Capabilities
- `provider-simplification`: Pure issues-and-labels status tracking model with GitHub Projects (v2) removed and roadmap/docs trimmed to remove SourceCraft while retaining GitLab as a planned provider.
- `project-discovery`: Global `config.yaml`/`config.yml` `repo -> obsidian` mapping (with legacy list compatibility), git worktree resolution via `git rev-parse --git-common-dir`, and offline local project loading.
- `agent-cli`: Local-first read commands (`yi list`, `yi show`), git-free status movement (`yi move`), enhanced `yi new` (`--label`, `--body` note seeding, `--json`), and `--json` output for `yi start` and `yi done`.

### Modified Capabilities
(none — this is the first OpenSpec change in the repository.)

## Impact

- **Removed files**:
  - `internal/provider/github/project.go`
  - `internal/provider/github/project_test.go`
  - `internal/provider/github/fakegraphql_test.go`
  - `internal/provider/providertest/statusfield.go`
  - `internal/provider/statusfield_test.go`
  - `internal/cli/statusfield_test.go`
  - `internal/reconcile/statusfield_test.go`
  - `docs/superpowers/specs/2026-10-23-github-projects-status-design.md`
- **Modified core/provider/config packages**:
  - `internal/domain/domain.go`, `internal/provider/provider.go`, `internal/provider/fake/fake.go`, `internal/provider/github/github.go`, `internal/provider/github/fakeserver_test.go`
  - `internal/config/config.go`, `internal/config/validate.go`, `internal/config/resolve.go` (+ tests)
  - `internal/reconcile/plan.go`, `internal/reconcile/apply.go`, `internal/reconcile/changes.go`
  - `internal/notes/notes.go` (seed `## Context` on initial creation, `StripFrontmatter` helper)
- **CLI additions & updates**:
  - New: `internal/cli/list.go`, `internal/cli/show.go`, `internal/cli/move.go` (+ tests)
  - Updated: `internal/cli/project.go`, `internal/cli/root.go`, `internal/cli/init.go`, `internal/cli/new.go`, `internal/cli/start.go`, `internal/cli/done.go`
- **Docs & release metadata**:
  - `README.md`, `docs/superpowers/specs/2026-10-21-yi-kanban-sync-design.md`, `.goreleaser.yaml`
- **External dependencies**: None added or removed (reuses `gopkg.in/yaml.v3`, `github.com/spf13/cobra`, `github.com/google/go-github/v93`, stdlib `encoding/json`, and `internal/branch.Slug`).
