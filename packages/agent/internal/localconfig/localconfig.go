// Package localconfig reads agent.yaml: what the agent backs up and which local hooks it runs.
// It lives on the host only. The controller sees a copy for display and can never change it.
package localconfig

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"gopkg.in/yaml.v3"

	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/lifecycle"
)

const defaultKeepRestores = 1

var sourceNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

type Hook struct {
	Run     []string      `json:"run"               yaml:"run"`
	Timeout time.Duration `json:"timeout,omitempty" yaml:"timeout"`
}

type Hooks struct {
	PreBackup   []Hook `json:"pre_backup,omitempty"   yaml:"pre_backup"`
	PostBackup  []Hook `json:"post_backup,omitempty"  yaml:"post_backup"`
	OnFailure   []Hook `json:"on_failure,omitempty"   yaml:"on_failure"`
	PreRestore  []Hook `json:"pre_restore,omitempty"  yaml:"pre_restore"`
	PostRestore []Hook `json:"post_restore,omitempty" yaml:"post_restore"`
}

type file struct {
	Schedule     string      `yaml:"schedule"`
	RestoreDir   string      `yaml:"restore_dir"`
	KeepRestores int         `yaml:"keep_restores"`
	Sources      []yaml.Node `yaml:"sources"`
	Hooks        Hooks       `yaml:"hooks"`
}

// ReportedSource is a source as the controller shows it: the raw settings, never expanded, so
// secrets from the environment stay on the host.
type ReportedSource struct {
	Name     string `json:"name"`
	Driver   string `json:"driver"`
	Settings any    `json:"settings"`
}

// Reported is the config the agent sends to the controller for display.
type Reported struct {
	Schedule     string           `json:"schedule"`
	RestoreDir   string           `json:"restore_dir"`
	KeepRestores int              `json:"keep_restores"`
	Sources      []ReportedSource `json:"sources"`
	Hooks        Hooks            `json:"hooks"`
}

type Config struct {
	// Schedule is used until the controller sends a valid policy.
	Schedule     string
	RestoreDir   string
	KeepRestores int
	Sources      []lifecycle.NamedSource
	Hooks        lifecycle.Hooks
	Reported     Reported
}

// JSON returns the reported config as canonical JSON and its SHA-256.
func (c Config) JSON() (string, string, error) {
	b, err := json.Marshal(c.Reported)
	if err != nil {
		return "", "", fmt.Errorf("agent.yaml: encode report: %w", err)
	}
	sum := sha256.Sum256(b)
	return string(b), hex.EncodeToString(sum[:]), nil
}

// Load reads and checks agent.yaml. Unknown fields fail, and so does a restore directory that
// overlaps live data, so a controller-triggered restore can never touch it.
func Load(path string, drivers driver.Registry) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("agent.yaml: %w", err)
	}
	return Parse(b, drivers)
}

func Parse(b []byte, drivers driver.Registry) (Config, error) {
	var f file
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return Config{}, fmt.Errorf("agent.yaml: %w", err)
	}
	if f.Schedule == "" {
		return Config{}, errors.New("agent.yaml: schedule is required")
	}
	if !filepath.IsAbs(f.RestoreDir) {
		return Config{}, errors.New("agent.yaml: restore_dir must be an absolute path")
	}
	if f.KeepRestores <= 0 {
		f.KeepRestores = defaultKeepRestores
	}
	if len(f.Sources) == 0 {
		return Config{}, errors.New("agent.yaml: at least one source is required")
	}
	cfg := Config{
		Schedule:     f.Schedule,
		RestoreDir:   filepath.Clean(f.RestoreDir),
		KeepRestores: f.KeepRestores,
		Sources:      make([]lifecycle.NamedSource, 0, len(f.Sources)),
		Hooks:        toLifecycleHooks(f.Hooks),
		Reported: Reported{
			Schedule:     f.Schedule,
			RestoreDir:   f.RestoreDir,
			KeepRestores: f.KeepRestores,
			Sources:      make([]ReportedSource, 0, len(f.Sources)),
			Hooks:        f.Hooks,
		},
	}
	for i := range f.Sources {
		src, reported, err := parseSource(&f.Sources[i], drivers)
		if err != nil {
			return Config{}, fmt.Errorf("agent.yaml: sources[%d]: %w", i, err)
		}
		if slices.ContainsFunc(cfg.Sources, func(s lifecycle.NamedSource) bool { return s.Name == reported.Name }) {
			return Config{}, fmt.Errorf("agent.yaml: source name %q is used twice", reported.Name)
		}
		cfg.Sources = append(cfg.Sources, src)
		cfg.Reported.Sources = append(cfg.Reported.Sources, reported)
	}
	if err := checkRestoreDir(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func parseSource(node *yaml.Node, drivers driver.Registry) (lifecycle.NamedSource, ReportedSource, error) {
	var fields map[string]yaml.Node
	if err := node.Decode(&fields); err != nil {
		return lifecycle.NamedSource{}, ReportedSource{}, err
	}
	var name, driverName string
	nameNode, driverNode := fields["name"], fields["driver"]
	if err := nameNode.Decode(&name); err != nil || !sourceNamePattern.MatchString(name) {
		return lifecycle.NamedSource{}, ReportedSource{}, fmt.Errorf(
			"name %q must be lowercase letters, digits, dashes or underscores", name)
	}
	if err := driverNode.Decode(&driverName); err != nil || driverName == "" {
		return lifecycle.NamedSource{}, ReportedSource{}, fmt.Errorf("%s: driver is required", name)
	}
	for key := range fields {
		if key != "name" && key != "driver" && key != driverName {
			return lifecycle.NamedSource{}, ReportedSource{}, fmt.Errorf("%s: unknown field %q", name, key)
		}
	}
	var section *yaml.Node
	var settings any
	if n, ok := fields[driverName]; ok {
		section = &n
		if err := n.Decode(&settings); err != nil {
			return lifecycle.NamedSource{}, ReportedSource{}, err
		}
	}
	src, err := drivers.Build(driverName, section)
	if err != nil {
		return lifecycle.NamedSource{}, ReportedSource{}, fmt.Errorf("%s: %w", name, err)
	}
	return lifecycle.NamedSource{Name: name, Source: src},
		ReportedSource{Name: name, Driver: driverName, Settings: settings}, nil
}

func checkRestoreDir(cfg Config) error {
	for _, s := range cfg.Sources {
		live, ok := s.Source.(lifecycle.LivePaths)
		if !ok {
			continue
		}
		for _, p := range live.LivePaths() {
			if lifecycle.Overlaps(cfg.RestoreDir, p) {
				return fmt.Errorf("agent.yaml: restore_dir %s overlaps %s of source %s", cfg.RestoreDir, p, s.Name)
			}
		}
	}
	return nil
}

func toLifecycleHooks(h Hooks) lifecycle.Hooks {
	conv := func(in []Hook) []lifecycle.Hook {
		out := make([]lifecycle.Hook, 0, len(in))
		for _, x := range in {
			out = append(out, lifecycle.Hook{Run: x.Run, Timeout: x.Timeout})
		}
		return out
	}
	return lifecycle.Hooks{
		PreBackup:   conv(h.PreBackup),
		PostBackup:  conv(h.PostBackup),
		OnFailure:   conv(h.OnFailure),
		PreRestore:  conv(h.PreRestore),
		PostRestore: conv(h.PostRestore),
	}
}
