# Spec Delta

## Purpose

Resolves the active Obsidian project reliably from the repository root, nested subdirectories, or linked git worktrees via a global config file, and lets local read commands run offline without provider authentication.

## ADDED Requirements

### Requirement: Global config lookup accepts both YAML extensions
When resolving the global project registry (after `--project`, `YI_PROJECT`, and walking up for `.issue-sync.yml`), `yi` SHALL check `$XDG_CONFIG_HOME/yi/` (or `~/.config/yi/` when `XDG_CONFIG_HOME` is unset) for `config.yaml` first, then `config.yml`.

#### Scenario: config.yaml takes precedence over config.yml
- **GIVEN** both `~/.config/yi/config.yaml` and `~/.config/yi/config.yml` exist
- **WHEN** `yi` resolves the project from the global registry
- **THEN** `yi` reads `config.yaml`

#### Scenario: Falls back to config.yml when config.yaml is absent
- **GIVEN** only `~/.config/yi/config.yml` exists
- **WHEN** `yi` resolves the project from the global registry
- **THEN** `yi` reads `config.yml`

### Requirement: Global projects supports explicit repo-to-Obsidian mapping and legacy list
In the global config file, `projects` SHALL accept either a mapping of `<repo-dir>: <obsidian-project-dir>` (supporting `~` expansion on both keys and values) or a legacy sequence of `<obsidian-project-dir>` entries (matched via each project's `git.repository`). When multiple entries contain the lookup directory, the longest (most specific) matching repository path MUST win.

#### Scenario: Explicit mapping resolves without git section in .issue-sync.yml
- **GIVEN** `config.yaml` maps `~/Projects/CarManager` to `~/Obsidian/01_Projects/CarManager` and the Obsidian project's `.issue-sync.yml` omits `git:`
- **WHEN** `yi` runs inside `~/Projects/CarManager/internal/api`
- **THEN** `yi` resolves `~/Obsidian/01_Projects/CarManager/.issue-sync.yml`

#### Scenario: Legacy list continues to resolve via git.repository
- **GIVEN** `config.yml` contains `projects: [~/Obsidian/01_Projects/CarManager]` and that project's `.issue-sync.yml` sets `git.repository: ~/Projects/CarManager`
- **WHEN** `yi` runs inside `~/Projects/CarManager`
- **THEN** `yi` resolves `~/Obsidian/01_Projects/CarManager/.issue-sync.yml`

#### Scenario: Most specific matching repository wins
- **GIVEN** `config.yaml` maps both `~/Projects` and `~/Projects/CarManager`
- **WHEN** `yi` runs inside `~/Projects/CarManager`
- **THEN** `yi` selects the project mapped from `~/Projects/CarManager`

### Requirement: Git worktree resolution maps back to the main repository
When `cwd` does not match any registered repository path directly, `yi` SHALL inspect `git rev-parse --git-common-dir` from `cwd` to determine the main repository root (resolving relative paths against `cwd` and taking the parent directory of the common git dir) and retry matching registered repository paths against that main repository root.

#### Scenario: Running inside a linked worktree outside the main repo
- **GIVEN** `config.yaml` maps `~/Projects/CarManager` to `~/Obsidian/01_Projects/CarManager` and a linked worktree exists at `~/Projects/.worktrees/CarManager/issue-42`
- **WHEN** `yi` runs inside `~/Projects/.worktrees/CarManager/issue-42`
- **THEN** `yi` resolves the main repository root to `~/Projects/CarManager` and loads `~/Obsidian/01_Projects/CarManager/.issue-sync.yml`

#### Scenario: Running outside any git repository
- **GIVEN** `cwd` is not a git repository and does not match any registered path
- **WHEN** `yi` resolves the project
- **THEN** `yi` fails cleanly with the project-not-found error without crashing

### Requirement: Offline local project loading
Commands that only read local state (`yi list` and `yi show`) MUST load `.issue-sync.yml`, `Kanban.md`, and the notes index without initializing the remote issue provider, contacting the network, or requiring authentication tokens.

#### Scenario: yi list succeeds without GitHub token
- **GIVEN** a valid project with `Kanban.md` and no `GITHUB_TOKEN`, `GH_TOKEN`, or `gh` CLI in the environment
- **WHEN** the user or an agent runs `yi list --json`
- **THEN** `yi` exits with code 0 and prints the local tasks as JSON

#### Scenario: yi show succeeds without GitHub token
- **GIVEN** a valid project with card `#42` on `Kanban.md` and no authentication tokens
- **WHEN** the user or an agent runs `yi show 42 --json`
- **THEN** `yi` exits with code 0 and prints the local task and note body as JSON
