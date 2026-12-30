package config

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// FileName is the canonical name of a project's config file.
const FileName = ".issue-sync.yml"

// ResolveInput holds every source Resolve consults, in priority order:
// Flag, then Env, then a walk up from Cwd, then the global registry at
// GlobalConfigPath.
type ResolveInput struct {
	Flag             string
	Env              string
	Cwd              string
	GlobalConfigPath string
}

// Resolve finds the path to the project's .issue-sync.yml, per spec §4:
//
//  1. Flag (e.g. --project), if set.
//  2. Env (e.g. YI_PROJECT), if set.
//  3. Walking up from Cwd looking for FileName.
//  4. The global registry at GlobalConfigPath: the project whose
//     git.repository contains Cwd (most specific match wins).
//
// Flag and Env may each point at either the project directory or
// directly at the config file. When either is set, it is authoritative:
// if it doesn't resolve to a config file, Resolve fails immediately
// rather than falling through to the next source.
func Resolve(in ResolveInput) (string, error) {
	if in.Flag != "" {
		return resolveExplicit(in.Flag)
	}
	if in.Env != "" {
		return resolveExplicit(in.Env)
	}

	if path, ok := walkUp(in.Cwd); ok {
		return path, nil
	}

	if path, ok := resolveGlobalRegistry(in.GlobalConfigPath, in.Cwd); ok {
		return path, nil
	}

	return "", fmt.Errorf(
		"no project found: pass --project, set YI_PROJECT, searched up from %s, or register the project in %s",
		in.Cwd, in.GlobalConfigPath,
	)
}

// GlobalConfigPath returns the path to the global project registry:
// under $XDG_CONFIG_HOME/yi/ (or ~/.config/yi/), checking config.yaml
// first and falling back to config.yml. If neither exists, it returns
// the config.yaml path for use in error messages.
func GlobalConfigPath(getenv func(string) string) string {
	var dir string
	if xdg := getenv("XDG_CONFIG_HOME"); xdg != "" {
		dir = filepath.Join(xdg, "yi")
	} else if home, err := os.UserHomeDir(); err == nil {
		dir = filepath.Join(home, ".config", "yi")
	} else {
		dir = filepath.Join(".config", "yi")
	}
	yamlPath := filepath.Join(dir, "config.yaml")
	if _, err := os.Stat(yamlPath); err == nil {
		return yamlPath
	}
	ymlPath := filepath.Join(dir, "config.yml")
	if _, err := os.Stat(ymlPath); err == nil {
		return ymlPath
	}
	return yamlPath
}

// resolveExplicit resolves a value that may point directly at a config
// file, or at the directory that contains one.
func resolveExplicit(value string) (string, error) {
	if info, err := os.Stat(value); err == nil && !info.IsDir() {
		return value, nil
	}
	path := filepath.Join(value, FileName)
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("no %s in %s", FileName, value)
	}
	return path, nil
}

// walkUp looks for FileName in dir, then each of its ancestors in turn.
func walkUp(dir string) (string, bool) {
	if dir == "" {
		return "", false
	}
	for {
		path := filepath.Join(dir, FileName)
		if _, err := os.Stat(path); err == nil {
			return path, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// globalRegistry is the shape of the global config: projects may be
// either a mapping of "<repo-dir>: <obsidian-project-dir>" or a legacy
// list of Obsidian project directories matched via each project's
// git.repository.
type globalRegistry struct {
	Projects yaml.Node `yaml:"projects"`
}

type registryEntry struct {
	repoDir string
	cfgPath string
}

// resolveGlobalRegistry reads the global registry at globalConfigPath
// and returns the config file of the registered project whose
// repository contains cwd (most specific match wins). If cwd does not
// match directly, it resolves the main git repository root via
// `git rev-parse --git-common-dir` so linked worktrees outside the main
// repository still resolve to the right Obsidian project. A missing
// global config file is not an error: it simply yields no match.
func resolveGlobalRegistry(globalConfigPath, cwd string) (string, bool) {
	if globalConfigPath == "" {
		return "", false
	}
	data, err := os.ReadFile(globalConfigPath)
	if err != nil {
		return "", false
	}

	var reg globalRegistry
	if err := yaml.Unmarshal(data, &reg); err != nil {
		return "", false
	}

	baseDir := filepath.Dir(globalConfigPath)
	entries := parseRegistryEntries(&reg.Projects, baseDir)
	if len(entries) == 0 {
		return "", false
	}

	if path, ok := matchRegistryEntries(entries, cwd); ok {
		return path, true
	}

	if mainRoot, ok := gitMainRepoRoot(cwd); ok {
		if path, ok := matchRegistryEntries(entries, mainRoot); ok {
			return path, true
		}
	}

	return "", false
}

func parseRegistryEntries(node *yaml.Node, baseDir string) []registryEntry {
	if node == nil || node.IsZero() {
		return nil
	}
	var entries []registryEntry
	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			repoDir, err := resolvePath(node.Content[i].Value, baseDir)
			if err != nil || repoDir == "" {
				continue
			}
			obsDir, err := resolvePath(node.Content[i+1].Value, baseDir)
			if err != nil || obsDir == "" {
				continue
			}
			cfgPath := filepath.Join(obsDir, FileName)
			if _, err := os.Stat(cfgPath); err != nil {
				continue
			}
			entries = append(entries, registryEntry{
				repoDir: repoDir,
				cfgPath: cfgPath,
			})
		}
	case yaml.SequenceNode:
		for _, item := range node.Content {
			expanded, err := resolvePath(item.Value, baseDir)
			if err != nil || expanded == "" {
				continue
			}
			cfg, err := Load(filepath.Join(expanded, FileName))
			if err != nil || cfg.Git == nil {
				continue
			}
			entries = append(entries, registryEntry{
				repoDir: cfg.Git.Repository,
				cfgPath: cfg.Path,
			})
		}
	}
	return entries
}

func matchRegistryEntries(entries []registryEntry, target string) (string, bool) {
	normTarget := canonicalPath(target)
	bestPath := ""
	bestLen := -1
	for _, e := range entries {
		normRepo := canonicalPath(e.repoDir)
		if !pathContains(normRepo, normTarget) {
			continue
		}
		if len(normRepo) > bestLen {
			bestLen = len(normRepo)
			bestPath = e.cfgPath
		}
	}
	if bestPath == "" {
		return "", false
	}
	return bestPath, true
}

func canonicalPath(p string) string {
	clean := filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return filepath.Clean(resolved)
	}
	return clean
}

// gitMainRepoRoot returns the main repository working tree root for cwd
// using `git -C <cwd> rev-parse --git-common-dir`, handling both the
// main checkout (relative ".git") and linked worktrees (path to the
// main repository's .git directory).
func gitMainRepoRoot(cwd string) (string, bool) {
	if cwd == "" {
		return "", false
	}
	cmd := exec.Command("git", "-C", cwd, "rev-parse", "--git-common-dir")
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	commonDir := strings.TrimSpace(string(out))
	if commonDir == "" {
		return "", false
	}
	if !filepath.IsAbs(commonDir) {
		commonDir = filepath.Join(cwd, commonDir)
	}
	return filepath.Dir(filepath.Clean(commonDir)), true
}

// pathContains reports whether target is base itself or a descendant of
// it, per filepath.Rel(base, target) having no ".." component.
func pathContains(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
