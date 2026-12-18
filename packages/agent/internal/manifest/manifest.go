// Package manifest describes, inside each snapshot, how to restore it without the agent host.
package manifest

import (
	"encoding/json"
	"fmt"

	"backuperrr/agent/internal/lifecycle"
	"backuperrr/agent/internal/localconfig"
)

const (
	FileName       = lifecycle.ManifestFile
	CurrentVersion = 1
)

type RestoreHooks struct {
	PreRestore  []localconfig.Hook `json:"pre_restore,omitempty"  yaml:"pre_restore"`
	PostRestore []localconfig.Hook `json:"post_restore,omitempty" yaml:"post_restore"`
}

// Manifest keeps ${VAR} references unexpanded, like localconfig.Reported.
type Manifest struct {
	Version      int                          `json:"version"`
	Agent        string                       `json:"agent"`
	AgentVersion string                       `json:"agent_version"`
	StagingDir   string                       `json:"staging_dir"`
	Sources      []localconfig.ReportedSource `json:"sources"`
	Hooks        RestoreHooks                 `json:"hooks"`
}

func New(agent, agentVersion, stagingDir string, reported localconfig.Reported) Manifest {
	return Manifest{
		Version:      CurrentVersion,
		Agent:        agent,
		AgentVersion: agentVersion,
		StagingDir:   stagingDir,
		Sources:      reported.Sources,
		Hooks:        RestoreHooks{PreRestore: reported.Hooks.PreRestore, PostRestore: reported.Hooks.PostRestore},
	}
}

func Encode(m Manifest) ([]byte, error) {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	return b, nil
}

// Decode rejects versions other than CurrentVersion.
func Decode(b []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return Manifest{}, fmt.Errorf("manifest: %w", err)
	}
	if m.Version != CurrentVersion {
		return Manifest{}, fmt.Errorf("manifest: version %d is not supported (want %d)", m.Version, CurrentVersion)
	}
	return m, nil
}
