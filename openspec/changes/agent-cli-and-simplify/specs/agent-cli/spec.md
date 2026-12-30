# Spec Delta

## Purpose

Exposes local-first, machine-readable commands so AI coding agents and scripts (such as `task-triage` and `wt-start`) can list tasks, read task notes, create labeled issues with seeded notes, and update issue statuses without touching git branches.

## ADDED Requirements

### Requirement: yi list reads local board tasks with optional status filter and JSON output
`yi list [--status <key>] [--json]` SHALL read strictly from local `Kanban.md` and the local notes index without calling the remote provider, preserving board order and failing on an unknown `--status` key. With `--json`, it SHALL print a JSON array (`[]` when empty, never `null`) containing `id`, `title`, `status`, `heading`, `checked`, `tags`, `meta`, `notePath`, `slug`, and offline-derived `url` (see `design.md`).

#### Scenario: List all local tasks as JSON
- **GIVEN** `Kanban.md` has card `#42` in `todo` with tag `#bug` and a linked note, plus an unpushed draft card without an `#id` in `backlog`
- **WHEN** the user runs `yi list --json`
- **THEN** `yi` exits 0 and outputs a 2-element JSON array in board order, with `id: 42`, `tags: ["#bug"]`, absolute `notePath`, non-empty `slug`, and derived `url` for the first item, and `id: null` and `url: ""` for the draft

#### Scenario: Filter by status key
- **GIVEN** `Kanban.md` has cards in `backlog` and `todo`
- **WHEN** the user runs `yi list --status todo --json`
- **THEN** `yi` outputs only the cards in `todo`

#### Scenario: Empty result returns empty JSON array
- **GIVEN** `Kanban.md` has no cards in `in-progress`
- **WHEN** the user runs `yi list --status in-progress --json`
- **THEN** `yi` exits 0 and outputs `[]`

#### Scenario: Unknown status key fails
- **GIVEN** a project without status key `review`
- **WHEN** the user runs `yi list --status review`
- **THEN** `yi` exits non-zero with an error naming unknown status `review`

### Requirement: yi show prints a single local task and its note body
`yi show <id> [--json]` SHALL accept `<id>` as `42` or `#42`, read strictly from local `Kanban.md` and the resolved local task note (never calling the remote provider), and fail if the issue is not on the board. With `--json`, it SHALL print a single JSON object containing all fields from `yi list` plus `body`, which is the resolved note file content with leading YAML frontmatter (`--- ... ---`) stripped and surrounding whitespace trimmed (or `""` if no note exists).

#### Scenario: Show task compatible with wt-start
- **GIVEN** card `#42` ("Bug: fix login crash") exists on `Kanban.md` with note `Tasks/42 Bug fix login crash.md` containing YAML frontmatter and Markdown sections
- **WHEN** `wt-start` runs `yi show 42 --json`
- **THEN** stdout is valid JSON where `.title` is `"Bug: fix login crash"`, `.body` is the note Markdown without leading frontmatter, `.slug` is `"bug-fix-login-crash"`, and `.notePath` is the absolute path to the note file

#### Scenario: Show task without a note
- **GIVEN** card `#57` exists on `Kanban.md` with no matching note file
- **WHEN** the user runs `yi show #57 --json`
- **THEN** stdout is valid JSON with `notePath: ""` and `body: ""`

#### Scenario: Show missing issue fails
- **GIVEN** issue `#999` is not on `Kanban.md`
- **WHEN** the user runs `yi show 999 --json`
- **THEN** `yi` exits with code 1 and prints an error stating `#999` is not on the board

### Requirement: yi new supports repeatable labels, seeds note context, and outputs JSON
`yi new "<title>" [--status <key>] [--body <text>] [--label <name>...] [--json]` SHALL accept repeatable `--label` / `-l` flags merged with the target status label (deduplicated case-insensitively), populate the newly created task note's `## Context` section with `--body` when non-empty (without overwriting any existing note), and with `--json` print `{id, title, status, heading, url, notePath, slug}`.

#### Scenario: New issue with body seeds note Context section
- **GIVEN** a project configured for GitHub
- **WHEN** the user runs `yi new "Bug: fix X" --body "fails on empty input" --label bug --json`
- **THEN** the remote issue is created with body `"fails on empty input"` and labels containing the status label and `bug` (case-insensitively deduplicated), the new note contains `"fails on empty input"` under `## Context`, and stdout is JSON with `id`, `title`, `status`, `heading`, `url`, `notePath`, and `slug`

#### Scenario: Existing note is never overwritten
- **GIVEN** a task note for the returned issue ID already exists on disk
- **WHEN** `yi new` creates the card and resolves the note
- **THEN** the existing note content is left unchanged

### Requirement: yi move updates issue status locally and remotely without touching git
`yi move <id> <status> [--json]` SHALL move issue `<id>` (accepting `42` or `#42`) to configured `<status>` both locally (moving the card, adjusting `[x]`/`[ ]` per `closeIssue`, or adding the card with a note if absent from the board after fetching it from the remote provider) and remotely (updating status labels and closing/reopening as required by `closeIssue`). It MUST NOT inspect or modify git branches. With `--json`, it SHALL print `{id, title, status, heading, url, notePath}`.

#### Scenario: Move existing card without touching git
- **GIVEN** card `#42` is in `todo` on `Kanban.md` and the repo has a `git:` section configured
- **WHEN** an agent runs `yi move 42 in-progress --json`
- **THEN** card `#42` moves to `in-progress` locally, remote labels update to `status:in-progress`, no git command is invoked, and stdout is JSON with `id: 42`, `status: "in-progress"`, and `notePath`

#### Scenario: Move issue absent from board adds card and note
- **GIVEN** open issue `#50` exists remotely but is not yet on `Kanban.md`
- **WHEN** an agent runs `yi move 50 in-progress --json`
- **THEN** `yi` fetches `#50`, adds its card and task note in `in-progress`, updates remote labels, and outputs JSON

#### Scenario: Move to unknown status fails before any remote mutation
- **GIVEN** a project without status key `paused`
- **WHEN** an agent runs `yi move 42 paused`
- **THEN** `yi` exits non-zero with an error naming unknown status `paused` and makes no local or remote changes

### Requirement: yi start and yi done support JSON output
`yi start <id> [--type <t>] [--no-branch] [--json]` SHALL output `{id, title, status, heading, url, notePath, branch}` (with `branch: ""` when git is unconfigured or `--no-branch` is passed), and `yi done <id> [--json]` SHALL output `{id, title, status, heading, url, notePath}`.

#### Scenario: yi start with --no-branch and --json
- **GIVEN** card `#42` exists locally and remotely
- **WHEN** the user runs `yi start 42 --no-branch --json`
- **THEN** stdout is JSON with `id: 42`, `status` equal to `startStatus`, absolute `notePath`, and `branch: ""`

#### Scenario: yi done with --json
- **GIVEN** card `#42` exists on `Kanban.md`
- **WHEN** the user runs `yi done 42 --json`
- **THEN** stdout is JSON with `id: 42`, `status` equal to `doneStatus`, and `notePath`
