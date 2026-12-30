package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/HayKor/yi/internal/branch"
	"github.com/HayKor/yi/internal/config"
	"github.com/HayKor/yi/internal/kanban"
)

// taskJSON is the machine-readable representation of a board card used
// by `yi list --json`.
type taskJSON struct {
	ID       *int     `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Heading  string   `json:"heading"`
	Checked  bool     `json:"checked"`
	Tags     []string `json:"tags"`
	Meta     []string `json:"meta"`
	NotePath string   `json:"notePath"`
	Slug     string   `json:"slug"`
	URL      string   `json:"url"`
}

// taskDetailJSON extends taskJSON with the local note body (frontmatter
// stripped) for `yi show --json`, keeping `.title`, `.body`, `.slug`,
// and `.notePath` directly consumable by scripts like `wt-start`.
type taskDetailJSON struct {
	taskJSON
	Body string `json:"body"`
}

type newResultJSON struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Heading  string `json:"heading"`
	URL      string `json:"url"`
	NotePath string `json:"notePath"`
	Slug     string `json:"slug"`
}

type moveResultJSON struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Heading  string `json:"heading"`
	URL      string `json:"url"`
	NotePath string `json:"notePath"`
}

type startResultJSON struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Heading  string `json:"heading"`
	URL      string `json:"url"`
	NotePath string `json:"notePath"`
	Branch   string `json:"branch"`
}

type doneResultJSON struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Heading  string `json:"heading"`
	URL      string `json:"url"`
	NotePath string `json:"notePath"`
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func cardTags(meta []string) []string {
	tags := make([]string, 0)
	for _, m := range meta {
		if strings.HasPrefix(m, "#") {
			tags = append(tags, m)
		}
	}
	return tags
}

func cardMeta(meta []string) []string {
	if len(meta) == 0 {
		return []string{}
	}
	out := make([]string, len(meta))
	copy(out, meta)
	return out
}

// issueURL derives an issue's web URL offline from cfg without talking
// to the remote tracker. For GitHub, it uses github.baseUrl's scheme
// and host when configured, otherwise https://github.com.
func issueURL(cfg *config.Config, id int) string {
	if id <= 0 || cfg.Repository == "" {
		return ""
	}
	if cfg.Provider != "github" {
		return ""
	}
	base := "https://github.com"
	if !cfg.ProviderOptions.IsZero() {
		var opts struct {
			BaseURL string `yaml:"baseUrl"`
		}
		if err := cfg.ProviderOptions.Decode(&opts); err == nil && opts.BaseURL != "" {
			if u, err := url.Parse(opts.BaseURL); err == nil && u.Scheme != "" && u.Host != "" {
				base = u.Scheme + "://" + u.Host
			}
		}
	}
	return fmt.Sprintf("%s/%s/issues/%d", base, cfg.Repository, id)
}

func buildTaskJSON(p *project, c *kanban.Card) taskJSON {
	var idPtr *int
	if c.IssueID > 0 {
		id := c.IssueID
		idPtr = &id
	}
	heading := string(c.Status)
	if st, ok := p.cfg.Status(c.Status); ok {
		heading = st.Heading
	}
	notePath, _ := p.store.Resolve(p.index, c.IssueID, c.Link)
	return taskJSON{
		ID:       idPtr,
		Title:    c.Title,
		Status:   string(c.Status),
		Heading:  heading,
		Checked:  c.Checked,
		Tags:     cardTags(c.Meta),
		Meta:     cardMeta(c.Meta),
		NotePath: notePath,
		Slug:     branch.Slug(c.Title),
		URL:      issueURL(p.cfg, c.IssueID),
	}
}
