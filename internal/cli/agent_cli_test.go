package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HayKor/yi/internal/config"
	"github.com/HayKor/yi/internal/domain"
	"github.com/HayKor/yi/internal/provider"
)

func githubConfigYAML(extra string) string {
	return `
provider: github
repository: my-org/my-repo
` + extra + `
statuses:
  backlog:
    heading: Backlog
    label: status:backlog
  todo:
    heading: Todo
    label: status:todo
  in-progress:
    heading: In Progress
    label: status:in-progress
  completed:
    heading: Completed
    label: status:completed
    closeIssue: true

defaultStatus: backlog
notes:
  create: always
`
}

func TestIssueURL(t *testing.T) {
	cases := []struct {
		name string
		yaml string
		id   int
		want string
	}{
		{"default github", githubConfigYAML(""), 42, "https://github.com/my-org/my-repo/issues/42"},
		{"enterprise baseUrl", githubConfigYAML("github:\n  baseUrl: https://ghe.example.com/api/v3/\n"), 7, "https://ghe.example.com/my-org/my-repo/issues/7"},
		{"draft id zero", githubConfigYAML(""), 0, ""},
		{"non-github provider", testConfigYAML, 42, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg, err := config.Parse([]byte(c.yaml), filepath.Join(t.TempDir(), ".issue-sync.yml"))
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			if got := issueURL(cfg, c.id); got != c.want {
				t.Errorf("issueURL() = %q, want %q", got, c.want)
			}
		})
	}
}

func TestListOfflineAndJSON(t *testing.T) {
	env := newTestEnv(t, "## Backlog\n\n- [ ] Draft idea\n\n## Todo\n\n- [ ] [[Tasks/42 Bug fix login|Bug fix login]] #bug @{2026-12-30} `#42`\n\n## In Progress\n\n## Completed\n")
	if err := os.WriteFile(filepath.Join(env.dir, ".issue-sync.yml"), []byte(githubConfigYAML("")), 0o644); err != nil {
		t.Fatal(err)
	}
	tasksDir := filepath.Join(env.dir, "Tasks")
	if err := os.MkdirAll(tasksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	notePath := filepath.Join(tasksDir, "42 Bug fix login.md")
	if err := os.WriteFile(notePath, []byte("---\nissue: 42\n---\n\n# Bug fix login\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Ensure list never touches the remote provider or auth tokens.
	env.deps.NewProvider = func(ctx context.Context, cfg provider.Config) (provider.IssueProvider, error) {
		return nil, errors.New("provider must not be initialized for yi list")
	}

	t.Run("all tasks", func(t *testing.T) {
		env.stdout.Reset()
		env.stderr.Reset()
		if code := env.run("list", "--json"); code != 0 {
			t.Fatalf("list --json = %d; stderr=%s", code, env.stderr.String())
		}
		var items []taskJSON
		if err := json.Unmarshal(env.stdout.Bytes(), &items); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, env.stdout.String())
		}
		if len(items) != 2 {
			t.Fatalf("len(items) = %d, want 2", len(items))
		}
		if items[0].ID != nil || items[0].Title != "Draft idea" || items[0].URL != "" {
			t.Errorf("draft = %+v", items[0])
		}
		if items[0].Tags == nil || items[0].Meta == nil {
			t.Errorf("expected empty slices, not nil: tags=%v meta=%v", items[0].Tags, items[0].Meta)
		}
		if items[1].ID == nil || *items[1].ID != 42 {
			t.Fatalf("item[1].ID = %v, want 42", items[1].ID)
		}
		if items[1].NotePath != notePath {
			t.Errorf("notePath = %q, want %q", items[1].NotePath, notePath)
		}
		if items[1].Slug != "bug-fix-login" {
			t.Errorf("slug = %q, want bug-fix-login", items[1].Slug)
		}
		if items[1].URL != "https://github.com/my-org/my-repo/issues/42" {
			t.Errorf("url = %q", items[1].URL)
		}
		if len(items[1].Tags) != 1 || items[1].Tags[0] != "#bug" {
			t.Errorf("tags = %v, want [#bug]", items[1].Tags)
		}
		if len(items[1].Meta) != 2 {
			t.Errorf("meta = %v, want 2 tokens", items[1].Meta)
		}
	})

	t.Run("filter by status", func(t *testing.T) {
		env.stdout.Reset()
		env.stderr.Reset()
		if code := env.run("list", "--status", "todo", "--json"); code != 0 {
			t.Fatalf("list --status todo --json = %d; stderr=%s", code, env.stderr.String())
		}
		var items []taskJSON
		if err := json.Unmarshal(env.stdout.Bytes(), &items); err != nil {
			t.Fatal(err)
		}
		if len(items) != 1 || *items[0].ID != 42 {
			t.Fatalf("items = %+v, want only #42", items)
		}
	})

	t.Run("empty status returns []", func(t *testing.T) {
		env.stdout.Reset()
		env.stderr.Reset()
		if code := env.run("list", "--status", "in-progress", "--json"); code != 0 {
			t.Fatalf("list --status in-progress --json = %d; stderr=%s", code, env.stderr.String())
		}
		if got := strings.TrimSpace(env.stdout.String()); got != "[]" {
			t.Errorf("stdout = %q, want []", got)
		}
	})

	t.Run("unknown status fails", func(t *testing.T) {
		env.stdout.Reset()
		env.stderr.Reset()
		if code := env.run("list", "--status", "review"); code != 1 {
			t.Fatalf("list --status review = %d, want 1", code)
		}
		if !strings.Contains(env.stderr.String(), `unknown status "review"`) {
			t.Errorf("stderr = %q", env.stderr.String())
		}
	})
}

func TestShowOfflineAndJSON(t *testing.T) {
	env := newTestEnv(t, "## Backlog\n\n## Todo\n\n- [ ] [[Tasks/42 Bug fix login crash|Bug: fix login crash]] `#42`\n- [ ] No note card `#57`\n\n## In Progress\n\n## Completed\n")
	if err := os.WriteFile(filepath.Join(env.dir, ".issue-sync.yml"), []byte(githubConfigYAML("")), 0o644); err != nil {
		t.Fatal(err)
	}
	tasksDir := filepath.Join(env.dir, "Tasks")
	if err := os.MkdirAll(tasksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	notePath := filepath.Join(tasksDir, "42 Bug fix login crash.md")
	noteContent := "---\nissue: 42\n---\n\n# Bug: fix login crash\n\n## Context\n\nCrash on empty token.\n"
	if err := os.WriteFile(notePath, []byte(noteContent), 0o644); err != nil {
		t.Fatal(err)
	}

	env.deps.NewProvider = func(ctx context.Context, cfg provider.Config) (provider.IssueProvider, error) {
		return nil, errors.New("provider must not be initialized for yi show")
	}

	t.Run("with note", func(t *testing.T) {
		env.stdout.Reset()
		env.stderr.Reset()
		if code := env.run("show", "42", "--json"); code != 0 {
			t.Fatalf("show 42 --json = %d; stderr=%s", code, env.stderr.String())
		}
		var detail taskDetailJSON
		if err := json.Unmarshal(env.stdout.Bytes(), &detail); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, env.stdout.String())
		}
		if detail.Title != "Bug: fix login crash" {
			t.Errorf("title = %q", detail.Title)
		}
		if detail.Slug != "bug-fix-login-crash" {
			t.Errorf("slug = %q", detail.Slug)
		}
		if detail.NotePath != notePath {
			t.Errorf("notePath = %q, want %q", detail.NotePath, notePath)
		}
		wantBody := "# Bug: fix login crash\n\n## Context\n\nCrash on empty token."
		if detail.Body != wantBody {
			t.Errorf("body = %q, want %q", detail.Body, wantBody)
		}
	})

	t.Run("without note and hash prefix", func(t *testing.T) {
		env.stdout.Reset()
		env.stderr.Reset()
		if code := env.run("show", "#57", "--json"); code != 0 {
			t.Fatalf("show #57 --json = %d; stderr=%s", code, env.stderr.String())
		}
		var detail taskDetailJSON
		if err := json.Unmarshal(env.stdout.Bytes(), &detail); err != nil {
			t.Fatal(err)
		}
		if detail.NotePath != "" || detail.Body != "" {
			t.Errorf("expected empty notePath/body, got %q / %q", detail.NotePath, detail.Body)
		}
	})

	t.Run("missing issue fails", func(t *testing.T) {
		env.stdout.Reset()
		env.stderr.Reset()
		if code := env.run("show", "999", "--json"); code != 1 {
			t.Fatalf("show 999 = %d, want 1", code)
		}
		if !strings.Contains(env.stderr.String(), "#999 is not on the board") {
			t.Errorf("stderr = %q", env.stderr.String())
		}
	})
}

func TestNewLabelsBodySeedAndJSON(t *testing.T) {
	env := newTestEnv(t, "## Backlog\n\n## Todo\n\n## In Progress\n\n## Completed\n")

	code := env.run("new", "Bug: fix X", "--status", "todo", "--body", "fails on empty input", "--label", "bug", "-l", "BUG", "-l", "priority:high", "--json")
	if code != 0 {
		t.Fatalf("new --json = %d; stderr=%s", code, env.stderr.String())
	}

	var res newResultJSON
	if err := json.Unmarshal(env.stdout.Bytes(), &res); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, env.stdout.String())
	}
	if res.ID != 1 || res.Status != "todo" || res.Heading != "Todo" || res.Slug != "bug-fix-x" {
		t.Errorf("unexpected JSON result: %+v", res)
	}
	if !filepath.IsAbs(res.NotePath) {
		t.Errorf("notePath should be absolute, got %q", res.NotePath)
	}

	iss := env.prov.Issue(1)
	if len(iss.Labels) != 3 {
		t.Errorf("labels = %v, want 3 deduplicated labels [status:todo bug priority:high]", iss.Labels)
	}

	data, err := os.ReadFile(res.NotePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "## Context\n\nfails on empty input\n") {
		t.Errorf("note missing seeded body:\n%s", data)
	}
}

func TestMoveCommand(t *testing.T) {
	t.Run("moves existing card without touching git", func(t *testing.T) {
		env := newTestEnv(t, "## Backlog\n\n## Todo\n\n- [ ] Fix crash `#42`\n\n## In Progress\n\n## Completed\n")
		repoDir := withGit(t, env)
		env.prov.Seed(domain.Issue{ID: 42, Title: "Fix crash", State: domain.IssueOpen, Labels: []string{"status:todo"}, URL: "https://fake/issues/42"})

		if code := env.run("move", "42", "in-progress", "--json"); code != 0 {
			t.Fatalf("move --json = %d; stderr=%s", code, env.stderr.String())
		}
		var res moveResultJSON
		if err := json.Unmarshal(env.stdout.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		if res.ID != 42 || res.Status != "in-progress" || res.Heading != "In Progress" {
			t.Errorf("unexpected move JSON: %+v", res)
		}
		if b := currentBranch(t, repoDir); b != "main" {
			t.Errorf("git branch changed to %q; yi move must not touch git", b)
		}
		iss := env.prov.Issue(42)
		if !iss.HasLabel("status:in-progress") || iss.HasLabel("status:todo") {
			t.Errorf("remote labels = %v, want status:in-progress", iss.Labels)
		}
	})

	t.Run("adds absent card with note", func(t *testing.T) {
		env := newTestEnv(t, "## Backlog\n\n## Todo\n\n## In Progress\n\n## Completed\n")
		env.prov.Seed(domain.Issue{ID: 50, Title: "New remote", State: domain.IssueOpen, Labels: []string{"status:todo"}, URL: "https://fake/issues/50"})

		if code := env.run("move", "#50", "in-progress", "--json"); code != 0 {
			t.Fatalf("move #50 --json = %d; stderr=%s", code, env.stderr.String())
		}
		var res moveResultJSON
		if err := json.Unmarshal(env.stdout.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		if res.NotePath == "" {
			t.Errorf("expected notePath to be created")
		}
		if !strings.Contains(env.kanban(), "`#50`") {
			t.Errorf("board missing #50:\n%s", env.kanban())
		}
	})

	t.Run("unknown status fails before remote calls", func(t *testing.T) {
		env := newTestEnv(t, "## Backlog\n\n## Todo\n\n## In Progress\n\n## Completed\n")
		if code := env.run("move", "42", "paused"); code != 1 {
			t.Fatalf("move paused = %d, want 1", code)
		}
		if calls := env.prov.Calls(); len(calls) != 0 {
			t.Errorf("expected zero provider calls, got %v", calls)
		}
	})
}

func TestStartAndDoneJSON(t *testing.T) {
	env := newTestEnv(t, "## Backlog\n\n## Todo\n\n- [ ] Login `#42`\n\n## In Progress\n\n## Completed\n")
	repoDir := withGit(t, env)
	env.prov.Seed(domain.Issue{ID: 42, Title: "Login", State: domain.IssueOpen, Labels: []string{"status:todo"}, URL: "https://fake/issues/42"})

	if code := env.run("start", "42", "--no-branch", "--json"); code != 0 {
		t.Fatalf("start --no-branch --json = %d; stderr=%s", code, env.stderr.String())
	}
	var startRes startResultJSON
	if err := json.Unmarshal(env.stdout.Bytes(), &startRes); err != nil {
		t.Fatalf("invalid start JSON: %v\n%s", err, env.stdout.String())
	}
	if startRes.ID != 42 || startRes.Status != "in-progress" || startRes.Branch != "" || startRes.NotePath == "" {
		t.Errorf("unexpected start --no-branch JSON: %+v", startRes)
	}

	env.stdout.Reset()
	if code := env.run("start", "42", "--json"); code != 0 {
		t.Fatalf("start --json = %d; stderr=%s", code, env.stderr.String())
	}
	if err := json.Unmarshal(env.stdout.Bytes(), &startRes); err != nil {
		t.Fatal(err)
	}
	if startRes.Branch != "feat/42-login" {
		t.Errorf("branch = %q, want feat/42-login", startRes.Branch)
	}
	if b := currentBranch(t, repoDir); b != "feat/42-login" {
		t.Errorf("currentBranch = %q, want feat/42-login", b)
	}

	env.stdout.Reset()
	if code := env.run("done", "42", "--json"); code != 0 {
		t.Fatalf("done --json = %d; stderr=%s", code, env.stderr.String())
	}
	var doneRes doneResultJSON
	if err := json.Unmarshal(env.stdout.Bytes(), &doneRes); err != nil {
		t.Fatalf("invalid done JSON: %v\n%s", err, env.stdout.String())
	}
	if doneRes.ID != 42 || doneRes.Status != "completed" || doneRes.Heading != "Completed" || doneRes.NotePath == "" {
		t.Errorf("unexpected done JSON: %+v", doneRes)
	}
}
