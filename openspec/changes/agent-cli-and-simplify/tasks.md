# Tasks

## 1. Remove GitHub Projects v2 and SourceCraft references

- [x] 1.1 Delete GitHub Projects (v2) files (`internal/provider/github/project.go`, `internal/provider/github/project_test.go`, `internal/provider/github/fakegraphql_test.go`, `internal/provider/providertest/statusfield.go`, `internal/provider/statusfield_test.go`, `internal/cli/statusfield_test.go`, `internal/reconcile/statusfield_test.go`, and `docs/superpowers/specs/2026-10-23-github-projects-status-design.md`) and verify none remain in the working tree.
- [x] 1.2 Remove status-field types, fields, and helpers from `internal/domain/domain.go` (`HasStatusField`, `Status`, `ProjectStatus`, `SameStatusName`), `internal/provider/provider.go` (`IssueUpdate.Status`, `StatusFielder`, `UsesStatusField`, `RequireLabels`, `Config.Statuses`), `internal/provider/fake/fake.go`, `internal/provider/github/github.go`, and `internal/provider/github/fakeserver_test.go`, leaving `github.baseUrl` as the only known option in `decodeOptions`; verify `go test ./internal/domain/... ./internal/provider/...` passes and `github.project` is rejected as an unknown option.
- [x] 1.3 Simplify `internal/config/config.go`, `internal/config/validate.go`, `internal/config/config_test.go`, `internal/reconcile/plan.go`, `internal/reconcile/apply.go`, `internal/reconcile/changes.go`, `internal/cli/project.go`, `internal/cli/new.go`, and `internal/cli/init.go` to remove `projectStatus`/`github.project` branches and restore mandatory non-empty `label` validation on every status; verify `go test ./internal/config/... ./internal/reconcile/... ./internal/cli/...` passes including a test that missing `label` fails validation.
- [x] 1.4 Remove GitHub Projects v2 and SourceCraft mentions from `README.md`, `docs/superpowers/specs/2026-10-21-yi-kanban-sync-design.md`, and `.goreleaser.yaml` while keeping GitLab noted as a planned future provider; verify with `grep -rniE "sourcecraft|projectStatus|github\.project" README.md .goreleaser.yaml internal/ docs/superpowers/specs/2026-10-21-yi-kanban-sync-design.md` returning no matches.

## 2. Project discovery and offline local loading

- [x] 2.1 Update `internal/config/resolve.go` so `GlobalConfigPath` checks `config.yaml` first and falls back to `config.yml`, and decode `projects:` via `yaml.Node` supporting both explicit `<repo-dir>: <obsidian-project-dir>` mapping (with `~` expansion on keys and values, no `git:` section required in `.issue-sync.yml`) and legacy sequence of Obsidian directories (matched via `git.repository`), choosing the longest matching path; verify with unit tests in `internal/config/resolve_test.go`.
- [x] 2.2 Add git worktree fallback resolution in `internal/config/resolve.go` using `git -C <cwd> rev-parse --git-common-dir` (handling relative `.git` and absolute common git dirs from linked worktrees outside the main repo) and verify with a real temp git repository + linked `git worktree add` test in `internal/config/resolve_test.go` (plus a non-git directory test).
- [x] 2.3 Split `loadProject` in `internal/cli/project.go` into `loadLocalProject` (config + `Kanban.md` + notes index) and `connectProvider`, keeping `loadProject` as their composition; verify existing `go test ./internal/cli/...` tests pass.

## 3. Notes and branch helpers

- [x] 3.1 Add `CreateWithBody(idx *Index, id int, title, body string) (string, error)` (with `Create` delegating with `""`) and `StripFrontmatter(data []byte) string` in `internal/notes/notes.go`, seeding `## Context` only when creating a new note file with non-empty `body` and never overwriting existing notes; verify with unit tests in `internal/notes/notes_test.go` covering body seeding, CRLF/LF frontmatter stripping, and existing-note preservation.
- [x] 3.2 Confirm `branch.Slug(title string) string` in `internal/branch/branch.go` satisfies agent/wt-start slug expectations (lowercase, Cyrillic transliteration, max 50 chars) and reuse it directly in CLI JSON output without duplicating slug logic; verify `go test ./internal/branch/...` passes.

## 4. Agent CLI commands and JSON output

- [x] 4.1 Add shared JSON DTOs and helpers (`taskJSON`, `mutationJSON`, `issueURL(cfg, id)` supporting `github.baseUrl`, and `#tag` extraction from `card.Meta`) in `internal/cli/` (e.g., `internal/cli/json.go` or alongside command files) and verify empty slices serialize as `[]` (never `null`).
- [x] 4.2 Implement `yi list [--status <key>] [--json]` in `internal/cli/list.go` using `loadLocalProject` (no provider/token required), preserving board order, validating `--status`, and returning JSON array per spec; register in `internal/cli/root.go` and verify with e2e CLI tests (offline with nil/failing `NewProvider`, filtering, drafts with `id: null`, empty `[]`, unknown status error).
- [x] 4.3 Implement `yi show <id> [--json]` in `internal/cli/show.go` using `loadLocalProject` (accepting `42` or `#42`), returning all `yi list` fields plus `body` from `notes.StripFrontmatter` (`""` when no note exists) compatible with `wt-start`'s `jq -r '.title'` and `jq -r '.body'`; register in `internal/cli/root.go` and verify with e2e CLI tests (offline, with note, without note, missing issue error).
- [x] 4.4 Update `yi new` in `internal/cli/new.go` with repeatable `--label` / `-l` (merged and deduplicated case-insensitively with the status label), note `## Context` seeding via `notes.CreateWithBody`, and `--json` output `{id, title, status, heading, url, notePath, slug}`; verify with e2e CLI tests.
- [x] 4.5 Implement `yi move <id> <status> [--json]` in `internal/cli/move.go` moving local card (and adding card + note if absent on board) and updating remote status/labels/state without touching git; validate `<status>` before remote calls; register in `internal/cli/root.go` and verify with e2e CLI tests (existing card, absent card, unknown status, git untouched).
- [x] 4.6 Add `--json` output to `yi start` (`internal/cli/start.go`, including `branch` field) and `yi done` (`internal/cli/done.go`); verify with e2e CLI tests.
- [x] 4.7 Document `yi list`, `yi show`, `yi move`, `yi new --label/--json`, `config.yaml` mapping format, and worktree resolution in `README.md`; verify examples match actual CLI flags.

## 5. Integration verification

- [x] 5.1 Run `go vet ./...` and `go test ./...` across the entire repository and verify all packages build and pass with zero failures.
- [x] 5.2 Run `openspec validate agent-cli-and-simplify` (if available) or build `./yi` and smoke-test `yi list --json` and `yi show <id> --json` against a temp project without `GITHUB_TOKEN` to verify offline behavior end-to-end.
