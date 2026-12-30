// Package config loads only explicitly registered local user configuration.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/rahul02dahiya/shigoto/internal/integrations/onedev"
)

type Project struct {
	ID            string `toml:"id"`
	Root          string `toml:"root"`
	Source        string `toml:"source"`
	Repo          string `toml:"repo"`
	DefaultBranch string `toml:"default_branch"`
	TodCommand    string `toml:"tod_command"`
	TodTrust      bool   `toml:"tod_trust"`
}

type Main struct {
	Schema        int       `toml:"schema_version"`
	Primary       string    `toml:"primary_agent"`
	AgentFiles    []string  `toml:"agent_files"`
	ModeFiles     []string  `toml:"mode_files"`
	MaxParallel   int       `toml:"max_parallel"`
	MaxPerProject int       `toml:"max_per_project"`
	Notifications bool      `toml:"notifications"`
	Projects      []Project `toml:"projects"`
}
type Agent struct {
	Schema          int      `toml:"schema_version"`
	Provider        string   `toml:"provider"`
	AuthMode        string   `toml:"auth_mode"`
	NativeTrust     bool     `toml:"native_trust"`
	Model           string   `toml:"model"`
	ID              string   `toml:"id"`
	Enabled         bool     `toml:"enabled"`
	Adapter         string   `toml:"adapter"`
	Command         string   `toml:"command"`
	Args            []string `toml:"args"`
	PromptTransport string   `toml:"prompt_transport"`
	OutputProtocol  string   `toml:"output_protocol"`
	SupportedModes  []string `toml:"supported_modes"`
	Models          []string `toml:"models"`
	Efforts         []string `toml:"reasoning_efforts"`
	SupportsResume  bool     `toml:"supports_resume"`
	SupportsPause   bool     `toml:"supports_pause"`
	EnvAllow        []string `toml:"env_allow"`
}
type Mode struct {
	Schema           int      `toml:"schema_version"`
	ID               string   `toml:"id"`
	Label            string   `toml:"label"`
	InstructionsFile string   `toml:"instructions_file"`
	Capabilities     []string `toml:"capabilities"`
	WritesWorkspace  bool     `toml:"writes_workspace"`
	RequiresApproval bool     `toml:"requires_approval"`
}
type Config struct {
	Main   Main
	Agents []Agent
	Modes  []Mode
}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
var envPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func DefaultPath() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "shigoto", "config.toml")
}
func DataDir() string {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "shigoto")
}
func decode(path string, v any) error {
	meta, err := toml.DecodeFile(path, v)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return fmt.Errorf("%s: unknown fields %v", path, unknown)
	}
	return nil
}
func resolve(base, path string) (string, error) {
	if path == "" {
		return "", errors.New("empty config path")
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	return filepath.Abs(filepath.Join(filepath.Dir(base), path))
}
func checkID(id string, seen map[string]bool) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("invalid identifier %q", id)
	}
	if seen[id] {
		return fmt.Errorf("duplicate identifier %q", id)
	}
	seen[id] = true
	return nil
}
func Load(path string) (Config, error) {
	var c Config
	if err := decode(path, &c.Main); err != nil {
		return c, err
	}
	if c.Main.Schema != 1 {
		return c, errors.New("unsupported schema_version; expected 1")
	}
	if c.Main.MaxParallel < 1 || c.Main.MaxParallel > 32 || c.Main.MaxPerProject < 1 || c.Main.MaxPerProject > c.Main.MaxParallel {
		return c, errors.New("require 1 <= max_per_project <= max_parallel <= 32")
	}
	projects := map[string]bool{}
	roots := map[string]bool{}
	for i := range c.Main.Projects {
		p := &c.Main.Projects[i]
		if err := checkID(p.ID, projects); err != nil {
			return c, err
		}
		if !filepath.IsAbs(p.Root) {
			return c, fmt.Errorf("project %s root must be absolute", p.ID)
		}
		canonical, err := filepath.EvalSymlinks(p.Root)
		if err != nil {
			return c, fmt.Errorf("project %s root: %w", p.ID, err)
		}
		info, err := os.Stat(canonical)
		if err != nil || !info.IsDir() {
			return c, fmt.Errorf("project %s root is not a directory", p.ID)
		}
		p.Root = canonical
		if roots[canonical] {
			return c, fmt.Errorf("duplicate project root %q", canonical)
		}
		roots[canonical] = true
		if p.Source != "local" && p.Source != "github" && p.Source != "onedev" && p.Source != "tod" {
			return c, fmt.Errorf("project %s has unsupported source", p.ID)
		}
		if p.Source == "github" && !regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`).MatchString(p.Repo) {
			return c, fmt.Errorf("invalid GitHub repo for %s", p.ID)
		}
		if p.Source == "onedev" || p.Source == "tod" {
			if !onedev.ValidProject(p.Repo) {
				return c, fmt.Errorf("invalid OneDev project path for %s", p.ID)
			}
			if _, err := onedev.New(p.TodCommand, p.TodTrust); err != nil {
				return c, fmt.Errorf("project %s: %w", p.ID, err)
			}
		} else if p.TodCommand != "" || p.TodTrust {
			return c, fmt.Errorf("tod settings require OneDev source for %s", p.ID)
		}

	}
	modeIDs := map[string]bool{}
	for _, f := range c.Main.ModeFiles {
		p, err := resolve(path, f)
		if err != nil {
			return c, err
		}
		var m Mode
		if err = decode(p, &m); err != nil {
			return c, err
		}
		if m.Schema != 1 {
			return c, fmt.Errorf("mode %s: invalid schema", m.ID)
		}
		if err = checkID(m.ID, modeIDs); err != nil {
			return c, err
		}
		if strings.TrimSpace(m.Label) == "" {
			return c, fmt.Errorf("mode %s: label required", m.ID)
		}
		if m.WritesWorkspace && !m.RequiresApproval {
			return c, fmt.Errorf("mode %s: write requires approval", m.ID)
		}
		if m.InstructionsFile != "" {
			m.InstructionsFile, err = resolve(p, m.InstructionsFile)
			if err != nil {
				return c, err
			}
			if info, err := os.Stat(m.InstructionsFile); err != nil || !info.Mode().IsRegular() {
				return c, fmt.Errorf("mode %s: instructions unavailable", m.ID)
			}
		}
		c.Modes = append(c.Modes, m)
	}
	agentIDs := map[string]bool{}
	for _, f := range c.Main.AgentFiles {
		p, err := resolve(path, f)
		if err != nil {
			return c, err
		}
		var a Agent
		if err = decode(p, &a); err != nil {
			return c, err
		}
		if a.Schema != 1 {
			return c, fmt.Errorf("agent %s: invalid schema", a.ID)
		}
		if err = checkID(a.ID, agentIDs); err != nil {
			return c, err
		}
		if a.Adapter != "fake" && a.Adapter != "process-jsonl-v1" && a.Adapter != "native-cli-v1" {
			return c, fmt.Errorf("agent %s: unsupported adapter %q", a.ID, a.Adapter)
		}
		if a.Adapter == "process-jsonl-v1" && (a.Command == "" || a.PromptTransport != "stdin-json" || a.OutputProtocol != "shigoto-jsonl-v1") {
			return c, fmt.Errorf("agent %s: invalid process protocol", a.ID)
		}
		if a.Adapter == "native-cli-v1" {
			if a.Provider != "codex" && a.Provider != "claude" && a.Provider != "gemini" && a.Provider != "agy" {
				return c, fmt.Errorf("agent %s: invalid native provider", a.ID)
			}
			if a.AuthMode != "session" && a.AuthMode != "api_key" {
				return c, fmt.Errorf("agent %s: invalid auth mode", a.ID)
			}
			if a.Enabled && !a.NativeTrust {
				return c, fmt.Errorf("agent %s: native trust opt-in required", a.ID)
			}
			if len(a.Args) != 0 || len(a.EnvAllow) != 0 {
				return c, fmt.Errorf("agent %s: native arguments/environment cannot be overridden", a.ID)
			}
		}
		for _, mode := range a.SupportedModes {
			if !modeIDs[mode] {
				return c, fmt.Errorf("agent %s: unknown mode %s", a.ID, mode)
			}
		}
		for _, env := range a.EnvAllow {
			if !envPattern.MatchString(env) {
				return c, fmt.Errorf("agent %s: invalid environment variable name", a.ID)
			}
		}
		for _, effort := range a.Efforts {
			if effort != "low" && effort != "medium" && effort != "high" {
				return c, fmt.Errorf("agent %s: unsupported effort", a.ID)
			}
		}
		c.Agents = append(c.Agents, a)
		if c.Main.Primary == "" && a.Enabled {
			c.Main.Primary = a.ID
		}
	}
	if c.Main.Primary != "" {
		if a, ok := c.Agent(c.Main.Primary); !ok || !a.Enabled {
			return c, errors.New("primary_agent must refer to an enabled configured agent")
		}
	}
	return c, nil
}
func (c Config) Agent(id string) (Agent, bool) {
	for _, a := range c.Agents {
		if a.ID == id {
			return a, true
		}
	}
	return Agent{}, false
}
func (c Config) Mode(id string) (Mode, bool) {
	for _, m := range c.Modes {
		if m.ID == id {
			return m, true
		}
	}
	return Mode{}, false
}
func (c Config) Project(id string) (Project, bool) {
	for _, p := range c.Main.Projects {
		if p.ID == id {
			return p, true
		}
	}
	return Project{}, false
}
func (c Config) Compatible(agent, mode string) bool {
	a, ok := c.Agent(agent)
	if !ok || !a.Enabled {
		return false
	}
	for _, m := range a.SupportedModes {
		if m == mode {
			return true
		}
	}
	return false
}
