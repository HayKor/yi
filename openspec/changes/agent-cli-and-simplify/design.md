# Design

## Context

`yi` (`v0.0.2`) is a Go CLI that synchronizes an Obsidian Kanban board (`Kanban.md`) and task notes (`Tasks/*.md`) with GitHub Issues. Today:
- GitHub Projects (v2) support was added in commits `7af1b4c` and `1134b40` (GraphQL client, `StatusFielder`, optional `label`, `projectStatus`, `HasStatusField`).
- `internal/config/resolve.go` reads only `config.yml` as a flat `projects:` list and matches `cwd` against `git.repository` by path prefix only (failing for linked git worktrees outside the main repo).
- `internal/cli/project.go`'s `loadProject` always initializes the remote provider, blocking offline local reads.
- `internal/notes/notes.go` creates notes with an empty `## Context` section, discarding `yi new --body`.
- `internal/branch/branch.go` already exports `Slug(title string) string` with Cyrillic transliteration.

See `proposal.md` for motivation and scope.

## Goals / Non-Goals

**Goals:**
- Reduce provider surface back to pure Issues + Labels so `yi` stays small and predictable.
- Let `yi list` and `yi show` run instantaneously offline with zero network calls or tokens.
- Resolve projects seamlessly from linked git worktrees (such as `../.worktrees/<repo>/issue-<id>`) using a single global `config.yaml`/`config.yml`.
- Expose stable JSON contracts tailored for AI agents and `wt-start` (`jq -r '.title'`, `jq -r '.body'`, `.slug`, `.notePath`).

**Non-Goals:**
- Creating or managing git worktrees inside `yi` (handled by `wt-start`).
- Orchestrating agent sessions (`yi agent`) or classifying bugs vs features (handled by `task-triage` + `herdr`).
- Bidirectional `yi sync` or syncing edits from task notes back to GitHub issue bodies.
- Adding GitLab implementation in this change (only keeping it in the roadmap).
- Adding file locking (`flock`) for concurrent `Kanban.md` writers in this change.

## Decisions

### 1. Clean removal of GitHub Projects (v2) and status fields
Delete `internal/provider/github/project.go`, `project_test.go`, `fakegraphql_test.go`, `internal/provider/providertest/statusfield.go`, `internal/provider/statusfield_test.go`, `internal/cli/statusfield_test.go`, `internal/reconcile/statusfield_test.go`, and `docs/superpowers/specs/2026-10-23-github-projects-status-design.md`. Remove `HasStatusField`/`Status`/`ProjectStatus`/`SameStatusName` from `internal/domain`, `StatusFielder`/`UsesStatusField`/`RequireLabels`/`IssueUpdate.Status`/`Config.Statuses` from `internal/provider`, `project` option from `internal/provider/github/github.go`, and status-field branches in `internal/config`, `internal/reconcile`, and `internal/cli`. Restore mandatory non-empty `label` validation in `internal/config/validate.go`.
- *Alternative considered*: Keeping `StatusFielder` as unused plumbing for hypothetical future providers. Rejected because it adds dead code and makes `label` optional without a consumer.

### 2. Dual-format global config (`.yaml`/`.yml`) + `git rev-parse --git-common-dir`
In `internal/config/resolve.go`:
- `GlobalConfigPath` checks `config.yaml` first and falls back to `config.yml` (defaulting to `config.yaml` path in error messages if neither exists).
- Decode `projects:` via `yaml.Node`:
  - `yaml.MappingNode`: `<repo-dir>: <obsidian-project-dir>`, expanding `~` and relative paths (relative to the global config directory). Does not require `git:` inside `.issue-sync.yml`.
  - `yaml.SequenceNode`: legacy list of `<obsidian-project-dir>`, loading each `.issue-sync.yml` to read `git.repository`.
- Match helper checks `cwd` directly using `pathContains(repoDir, cwd)` (picking longest match). If no match is found, run `git -C <cwd> rev-parse --git-common-dir`; if it succeeds, normalize relative output against `cwd`, take `filepath.Dir(commonDir)` as the main repo root, and re-run `pathContains` against that root.
- *Rationale*: Linked worktrees placed in `../.worktrees/<repo>/issue-<id>` always report `<main-repo>/.git` as `--git-common-dir`, whereas a main repo returns `.git` (relative). Using `filepath.Clean` + `filepath.EvalSymlinks` (best effort) avoids symlink mismatches.
- *Alternative considered*: Requiring users to pass `--project` or `YI_PROJECT` inside worktrees. Rejected because `wt-start` and agents should just run `yi show 42 --json` from any worktree directory.

### 3. Split `loadLocalProject` from provider connection
In `internal/cli/project.go`, extract `loadLocalProject(d, flag)` (resolves config, loads `.issue-sync.yml`, parses `Kanban.md`, loads `notes.Index`) and `connectProvider(ctx, d, cfg)`. `loadProject` becomes `loadLocalProject` + `connectProvider`. `list` and `show` call only `loadLocalProject`.
- *Rationale*: Offline reads are faster, work in network-restricted sandboxes, and never fail on expired/missing tokens.

### 4. Offline issue URL derivation
Add a small CLI helper `issueURL(cfg *config.Config, id int) string`:
- If `id <= 0` or `cfg.Repository == ""`, return `""`.
- If `cfg.Provider == "github"`: if `github.baseUrl` is configured, derive `<scheme>://<host>/<repository>/issues/<id>`; otherwise `https://github.com/<repository>/issues/<id>`.
- For other providers, return `""` until implemented.
- *Rationale*: Gives agents and humans clickable issue URLs in `yi list --json` and `yi show --json` without touching the network.

### 5. Seeding `## Context` in new notes & stripping frontmatter
In `internal/notes/notes.go`:
- Add `CreateWithBody(idx *Index, id int, title, body string) (string, error)` (or have `Create` delegate with `body == ""` to keep existing callers untouched). When creating a brand-new note file with non-empty `body`, write `## Context\n\n<body>\n\n## Implementation plan\n\n## Notes\n`. Never modify an existing note.
- Add `StripFrontmatter(data []byte) string`: strips a leading `---\n...\n---\n` YAML block (handling CRLF as well) and trims leading/trailing whitespace.
- *Rationale*: `yi new "Bug: ..." --body "..."` becomes immediately visible to agents reading local source of truth via `yi show <id> --json` or by reading `notePath`.

### 6. Shared JSON DTOs and `wt-start` compatibility
Define clean JSON output structs in `internal/cli` (e.g., `taskJSON` for `list`/`show`, `mutationJSON` for `new`/`move`/`start`/`done`).
- `tags`: filtered subset of `card.Meta` starting with `#` (non-nil `[]string{}` when empty).
- `meta`: copy of `card.Meta` (non-nil `[]string{}` when empty).
- `yi show --json` returns `{id, title, status, heading, checked, tags, meta, notePath, slug, url, body}` so `wt-start` can call it verbatim:
  ```bash
  if command -v yi >/dev/null 2>&1 && yi show "$ISSUE" --json 2>/dev/null; then
    return 0
  fi
  ```
  Both `jq -r '.title // "task"'` and `jq -r '.body // ""'` work out of the box, and `wt-start` can optionally reuse `.slug` directly instead of its ASCII-only `sed` fallback (preserving Cyrillic transliteration).
- `yi list --json` always serializes empty results as `[]`, never `null`.

### 7. Shared status-change helper for `move`, `start`, and `done`
`yi move <id> <status>` reuses the same reconcile `AddCard`/`MoveCard`/`LinkNote`/`SetStatus` flow as `yi start`, except without calling `startBranch`. Keep `yi start` and `yi done` behavior intact and add `--json` flags to both. `yi new` adds repeatable `StringArrayVarP(&labels, "label", "l", nil, ...)` and merges with the status label using case-insensitive deduplication before calling `CreateIssue`.

### 8. Concurrent `Kanban.md` writes
`yi` retains its existing optimistic concurrency check (`sha256` + `kanban.ErrModified`). When multiple `herdr` workers operate in parallel worktrees, either the parent session calls `yi done <id>` after merging each worktree or a colliding worker simply re-runs the command.

## Risks / Trade-offs

- **Breaking change for `github.project` configs** → Document clearly in release notes and proposal; users migrate by removing `github.project` / `projectStatus` and ensuring every status has `label`.
- **Git worktree lookup spawns one `git` subprocess when direct prefix doesn't match** → Only invoked on a prefix miss inside `resolveGlobalRegistry`, so projects matched directly or via `.issue-sync.yml` walk-up pay zero overhead.
- **`yi new --body` diverges from remote issue body later** → Intentional per `yi`'s core design (note body is local context, never continuously synced with issue body). `--body` is strictly an initial seed for `## Context`.
- **`yi list`/`yi show` do not reflect unpulled remote-only issues** → Intentional because local Obsidian state is the source of truth; users run `yi pull` when they want remote updates.
- **Concurrent `yi done` from parallel worktrees may hit `kanban.ErrModified`** → Safe by design (no silent data loss); caller retries or parent session runs `yi done` sequentially after merge.

## Migration Plan

1. Remove `github:` `project` key and any `projectStatus` keys from `.issue-sync.yml`.
2. Ensure every entry under `statuses:` specifies a unique `label` (e.g., `status:backlog`, `status:todo`, `status:in-progress`, `status:done`).
3. Optionally move repo-to-Obsidian mappings into `~/.config/yi/config.yaml`:
   ```yaml
   projects:
     ~/Projects/CarManager: ~/Obsidian/01_Projects/CarManager
   ```
   Existing `config.yml` list configs continue to work without changes.
