package recovery

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"backuperrr/agent/internal/lifecycle"
	"backuperrr/pkg/restic"
	"backuperrr/pkg/seal"
)

const bytesPerMiB = 1 << 20

type plan struct {
	kit     seal.RecoveryKit
	kind    RepoKind
	snap    restic.Snapshot
	size    restic.Stats
	workDir string
	engine  *lifecycle.Engine
	unset   []string
}

// printPlan never prints a repo URL: it holds a password.
func printPlan(out io.Writer, p plan) {
	e := p.engine
	fmt.Fprintln(out, "Restore plan")
	fmt.Fprintf(out, "  agent:     %s\n", p.kit.Agent)
	fmt.Fprintf(out, "  repo:      %s\n", p.kind)
	fmt.Fprintf(out, "  snapshot:  %s\n", p.snap.ID)
	if p.snap.Original != "" {
		fmt.Fprintf(out, "  original:  %s\n", p.snap.Original)
	}
	fmt.Fprintf(out, "  time:      %s (set by the agent)\n", p.snap.Time.Format(timeLayout))
	fmt.Fprintf(out, "  host:      %s\n", p.snap.Hostname)
	fmt.Fprintf(out, "  tags:      %s\n", strings.Join(p.snap.Tags, ", "))
	fmt.Fprintf(out, "  size:      %.1f MiB in %d files (whole snapshot)\n",
		float64(p.size.TotalSize)/bytesPerMiB, p.size.TotalFileCount)
	fmt.Fprintf(out, "  work dir:  %s (needs room for the restored copy; on the target's filesystem is fastest)\n",
		p.workDir)
	if e.Root == "" {
		fmt.Fprintln(out, "  target:    the live paths themselves")
	} else {
		fmt.Fprintf(out, "  target:    live paths under %s\n", e.Root)
	}

	fmt.Fprintln(out, "\nEach source is verified before anything live is touched. Then, in order:")
	printHooks(out, "pre_restore hook", e.Hooks.PreRestore)
	r := lifecycle.Restore{
		RunID:      "",
		SnapshotID: p.snap.ID,
		Restored:   filepath.Join(e.RestoreDir, "<run>"),
		Staging:    "",
		InPlace:    true,
		Root:       e.Root,
	}
	for _, s := range e.Sources {
		r.Staging = filepath.Join(e.StagingDir, s.Name)
		d, ok := s.Source.(lifecycle.RestoreDescriber)
		if !ok {
			fmt.Fprintf(out, "  %s: driver-specific restore\n", s.Name)
			continue
		}
		for _, line := range d.DescribeRestore(r) {
			fmt.Fprintf(out, "  %s: %s\n", s.Name, line)
		}
	}
	printHooks(out, "post_restore hook", e.Hooks.PostRestore)

	if len(p.unset) > 0 {
		fmt.Fprintf(out, "\nThese variables are used but not set (pass them with docker run -e): %s\n",
			strings.Join(p.unset, ", "))
	}
	fmt.Fprintln(out, "\nThe plan comes from the snapshot, which the agent wrote. Check every path and command.")
}

func printHooks(out io.Writer, label string, hooks []lifecycle.Hook) {
	for _, h := range hooks {
		fmt.Fprintf(out, "  %s: run %q\n", label, h.Run)
	}
}
