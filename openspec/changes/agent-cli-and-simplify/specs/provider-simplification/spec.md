# Spec Delta

## Purpose

Keeps `yi` focused on a pure issues-and-labels synchronization model with GitHub as the current provider and GitLab kept only as a planned future provider.

## ADDED Requirements

### Requirement: Pure issue-and-label status tracking
Every configured status in `.issue-sync.yml` SHALL declare a non-empty `label`, and `yi` MUST store and read issue status solely via issue labels (plus `open`/`closed` state for the `closeIssue` column). Project status fields (`github.project` and `statuses.<key>.projectStatus`) and GraphQL project synchronization MUST NOT be supported.

#### Scenario: Missing status label fails validation
- **GIVEN** a `.issue-sync.yml` where one or more entries under `statuses` omit `label` or set it to empty string
- **WHEN** `yi` loads and validates the config
- **THEN** validation fails with an error identifying the status missing `label`

#### Scenario: Unknown GitHub project option is rejected
- **GIVEN** a `.issue-sync.yml` with `github.project: 1`
- **WHEN** the GitHub provider decodes its options
- **THEN** `yi` fails with an error reporting `project` as an unknown option

#### Scenario: GitHub provider uses REST issues and labels only
- **GIVEN** a valid `.issue-sync.yml` with `provider: github` and labels configured on every status
- **WHEN** `yi` runs `status`, `pull`, `push`, `new`, `start`, `move`, or `done`
- **THEN** `yi` interacts exclusively with GitHub REST issue/label endpoints and issues no GraphQL requests

### Requirement: Documentation and roadmap scope
Active documentation, starter config templates, and release notes MUST NOT describe GitHub Projects (v2) integration or SourceCraft support. GitLab MAY remain documented as a planned future provider.

#### Scenario: Starter config omits project options
- **GIVEN** an empty directory
- **WHEN** a user runs `yi init`
- **THEN** the generated `.issue-sync.yml` contains `label` on every status and does not reference `github.project` or `projectStatus`

#### Scenario: Active docs exclude SourceCraft and keep GitLab as planned
- **GIVEN** `README.md` and `docs/superpowers/specs/2026-10-21-yi-kanban-sync-design.md`
- **WHEN** inspected after the change
- **THEN** neither file references SourceCraft or GitHub Projects (v2), and GitLab remains noted as a future provider
