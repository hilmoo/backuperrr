// Package manifest reads the agent's own description of what to back up.
package manifest

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Manifest struct {
	App    string `yaml:"app"`
	Driver string `yaml:"driver"`
	// Schedule is the cron expression used until the controller sends a policy.
	Schedule    string             `yaml:"schedule"`
	Files       *FilesConfig       `yaml:"files"`
	Vaultwarden *VaultwardenConfig `yaml:"vaultwarden"`
}

type FilesConfig struct {
	Paths    []string `yaml:"paths"`
	Excludes []string `yaml:"excludes"`
}

type VaultwardenConfig struct {
	// DataDir is Vaultwarden's data folder, mounted read-only.
	DataDir string `yaml:"data_dir"`
}

func Load(path string) (Manifest, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("manifest: %w", err)
	}
	var m Manifest
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err = dec.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("manifest %s: %w", path, err)
	}
	if m.App == "" || m.Driver == "" {
		return Manifest{}, errors.New("manifest: app and driver are required")
	}
	return m, nil
}
