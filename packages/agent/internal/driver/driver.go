package driver

import (
	"bytes"
	"fmt"

	"gopkg.in/yaml.v3"

	"backuperrr/agent/internal/lifecycle"
)

// Factory receives a decode func that fails on fields v does not have.
type Factory func(decode func(v any) error) (lifecycle.Source, error)

type Registry map[string]Factory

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

func StrictDecode(node *yaml.Node, v any) error {
	b, err := yaml.Marshal(node)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	return dec.Decode(v)
}
