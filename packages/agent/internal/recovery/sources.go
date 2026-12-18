package recovery

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/lifecycle"
	"backuperrr/agent/internal/localconfig"
	"backuperrr/agent/internal/manifest"
)

// overrides is the --config file. A nil Sources or Hooks keeps the manifest's.
type overrides struct {
	Sources []yaml.Node            `yaml:"sources"`
	Hooks   *manifest.RestoreHooks `yaml:"hooks"`
}

type sourceSet struct {
	sources   []lifecycle.NamedSource
	hooks     lifecycle.Hooks
	unsetVars []string
}

func loadConfig(path string) (overrides, error) {
	var o overrides
	if path == "" {
		return o, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return o, fmt.Errorf("--config: %w", err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err = dec.Decode(&o); err != nil {
		return o, fmt.Errorf("--config: %w", err)
	}
	return o, nil
}

// buildSources runs the manifest's sources through the same strict parsing as agent.yaml, after
// replacing those that --config redefines.
func buildSources(m manifest.Manifest, cfg overrides, drivers driver.Registry, only []string) (sourceSet, error) {
	reported := m.Sources
	if cfg.Sources != nil {
		_, replacements, err := localconfig.ParseSources(cfg.Sources, drivers)
		if err != nil {
			return sourceSet{}, fmt.Errorf("--config: %w", err)
		}
		if reported, err = replaceSources(reported, replacements); err != nil {
			return sourceSet{}, err
		}
	}
	hooks := m.Hooks
	if cfg.Hooks != nil {
		hooks = *cfg.Hooks
	}

	if len(only) > 0 {
		picked := make([]localconfig.ReportedSource, 0, len(only))
		for _, name := range only {
			i := slices.IndexFunc(reported, func(s localconfig.ReportedSource) bool { return s.Name == name })
			if i < 0 {
				return sourceSet{}, fmt.Errorf("--source %q: the snapshot has no such source (it has %s)",
					name, strings.Join(names(reported), ", "))
			}
			picked = append(picked, reported[i])
		}
		reported = picked
	}
	if len(reported) == 0 {
		return sourceSet{}, errors.New("no sources to restore")
	}

	nodes := make([]yaml.Node, 0, len(reported))
	for _, r := range reported {
		n, err := toNode(r)
		if err != nil {
			return sourceSet{}, fmt.Errorf("source %s: %w", r.Name, err)
		}
		nodes = append(nodes, n)
	}
	sources, _, err := localconfig.ParseSources(nodes, drivers)
	if err != nil {
		return sourceSet{}, fmt.Errorf("manifest: %w", err)
	}
	return sourceSet{
		sources: sources,
		hooks: localconfig.ToLifecycleHooks(localconfig.Hooks{
			PreBackup: nil, PostBackup: nil, OnFailure: nil,
			PreRestore: hooks.PreRestore, PostRestore: hooks.PostRestore,
		}),
		unsetVars: unsetVars(reported, hooks),
	}, nil
}

// replaceSources keeps the manifest's order. Without a manifest, base is empty and every
// replacement is added.
func replaceSources(base, replacements []localconfig.ReportedSource) ([]localconfig.ReportedSource, error) {
	if len(base) == 0 {
		return replacements, nil
	}
	out := slices.Clone(base)
	for _, r := range replacements {
		i := slices.IndexFunc(out, func(s localconfig.ReportedSource) bool { return s.Name == r.Name })
		if i < 0 {
			return nil, fmt.Errorf("--config: source %q is not in the snapshot's manifest (it has %s)",
				r.Name, strings.Join(names(base), ", "))
		}
		out[i] = r
	}
	return out, nil
}

func toNode(r localconfig.ReportedSource) (yaml.Node, error) {
	fields := map[string]any{"name": r.Name, "driver": r.Driver}
	if r.Settings != nil {
		fields[r.Driver] = r.Settings
	}
	var n yaml.Node
	err := n.Encode(fields)
	return n, err
}

func names(sources []localconfig.ReportedSource) []string {
	out := make([]string, 0, len(sources))
	for _, s := range sources {
		out = append(out, s.Name)
	}
	return out
}

// unsetVars lists the ${VAR}s the restore would expand from an environment that lacks them.
// The engine sets the BACKUP_* variables itself.
func unsetVars(sources []localconfig.ReportedSource, hooks manifest.RestoreHooks) []string {
	var found []string
	visit := func(s string) {
		os.Expand(s, func(name string) string {
			if _, ok := os.LookupEnv(
				name,
			); !ok && !strings.HasPrefix(name, "BACKUP_") &&
				!slices.Contains(found, name) {
				found = append(found, name)
			}
			return ""
		})
	}
	for _, s := range sources {
		walkStrings(s.Settings, visit)
	}
	for _, h := range slices.Concat(hooks.PreRestore, hooks.PostRestore) {
		for _, a := range h.Run {
			visit(a)
		}
	}
	slices.Sort(found)
	return found
}

func walkStrings(v any, visit func(string)) {
	switch x := v.(type) {
	case string:
		visit(x)
	case []any:
		for _, e := range x {
			walkStrings(e, visit)
		}
	case map[string]any:
		for _, e := range x {
			walkStrings(e, visit)
		}
	}
}
