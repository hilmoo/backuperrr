// Package driver turns a source's section of agent.yaml into a lifecycle.Source.
package driver

import (
	"bytes"
	"fmt"

	"gopkg.in/yaml.v3"

	"backuperrr/agent/internal/lifecycle"
)

// Factory builds a source from its decoded section. decode fills v strictly: unknown fields fail.
type Factory func(decode func(v any) error) (lifecycle.Source, error)

// Registry maps a driver name, as written in agent.yaml, to its factory.
type Registry map[string]Factory

// Build decodes section with the named driver.
func (r Registry) Build(driverName string, section *yaml.Node) (lifecycle.Source, error) {
	f, ok := r[driverName]
	if !ok {
		return nil, fmt.Errorf("unknown driver %q", driverName)
	}
	if section == nil {
		return nil, fmt.Errorf("driver %s needs a %q section", driverName, driverName)
	}
	return f(func(v any) error { return StrictDecode(section, v) })
}

// StrictDecode decodes node into v and rejects fields v does not have.
func StrictDecode(node *yaml.Node, v any) error {
	b, err := yaml.Marshal(node)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	return dec.Decode(v)
}
