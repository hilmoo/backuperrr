// Package recovery restores a snapshot through the drivers on a machine that has only the
// recovery kit and the operator key: no agent state, no agent.yaml, no controller.
package recovery

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/google/uuid"

	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/lifecycle"
	"backuperrr/agent/internal/manifest"
	"backuperrr/agent/internal/state"
	"backuperrr/pkg/restic"
	"backuperrr/pkg/seal"
)

type RepoKind string

const (
	RepoGateway RepoKind = "gateway"
	RepoStorage RepoKind = "storage"
	RepoCopy    RepoKind = "copy"
)

const (
	Latest     = "latest"
	lockName   = "recover.lock"
	columnPad  = 2
	timeLayout = "2006-01-02 15:04:05 MST"
)

type Restic interface {
	lifecycle.Restic
	Snapshots(ctx context.Context) ([]restic.Snapshot, error)
	Dump(ctx context.Context, snapshot, path string) ([]byte, error)
	RestoreSize(ctx context.Context, snapshot string) (restic.Stats, error)
}

type Options struct {
	KitPath      string
	IdentityPath string
	// Snapshot is an ID (or prefix) as the main repo knows it, or Latest.
	Snapshot string
	Repo     RepoKind
	// Sources empty means every source.
	Sources    []string
	Root       string
	ConfigPath string
	// StagingDir is used only for snapshots without a manifest.
	StagingDir string
	WorkDir    string
	List       bool
	Yes        bool
	Drivers    driver.Registry
	// NewRestic receives the RESTIC_* environment for the chosen repo.
	NewRestic func(env []string) Restic
}

func DefaultRestic(env []string) Restic {
	return restic.Runner{Binary: "", Env: env, RetryLock: 0}
}

// Run touches nothing outside WorkDir before the operator confirms the printed plan.
func Run(ctx context.Context, opts Options, in io.Reader, out io.Writer) error {
	kit, err := openKit(opts.KitPath, opts.IdentityPath)
	if err != nil {
		return err
	}
	repo, err := repoURL(kit, opts.Repo)
	if err != nil {
		return err
	}
	if err = checkKitRepository(repo, opts.Repo); err != nil {
		return err
	}
	workDir, err := filepath.Abs(opts.WorkDir)
	if err != nil {
		return err
	}
	rst := opts.NewRestic([]string{
		"RESTIC_REPOSITORY=" + repo,
		"RESTIC_PASSWORD=" + kit.RecoveryPassword,
		"RESTIC_CACHE_DIR=" + filepath.Join(workDir, ".cache"),
	})

	snaps, err := agentSnapshots(ctx, rst, kit.Agent)
	if err != nil {
		return err
	}
	if opts.List {
		return printSnapshots(out, snaps)
	}
	snap, err := pickSnapshot(snaps, opts.Snapshot, opts.Repo)
	if err != nil {
		return err
	}
	if opts.Snapshot == Latest {
		fmt.Fprintln(out, "warning: the agent sets each snapshot's time, so a compromised agent can make a junk "+
			"snapshot look newest. Prefer an ID from the UI's restore dialog (first-seen times).")
	}

	cfg, err := loadConfig(opts.ConfigPath)
	if err != nil {
		return err
	}
	m, err := readManifest(ctx, rst, snap, cfg, opts.StagingDir)
	if err != nil {
		return err
	}
	set, err := buildSources(m, cfg, opts.Drivers, opts.Sources)
	if err != nil {
		return err
	}
	root := opts.Root
	if root != "" {
		if root, err = filepath.Abs(root); err != nil {
			return err
		}
	}

	engine := &lifecycle.Engine{
		Agent:        kit.Agent,
		Sources:      set.sources,
		Hooks:        set.hooks,
		Restic:       rst,
		StagingDir:   m.StagingDir,
		RestoreDir:   filepath.Join(workDir, "restores"),
		KeepRestores: 1,
		Manifest:     nil,
		Root:         root,
	}
	size, err := rst.RestoreSize(ctx, snap.ID)
	if err != nil {
		return err
	}
	printPlan(out, plan{
		kit: kit, kind: opts.Repo, snap: snap, size: size, workDir: workDir, engine: engine, unset: set.unsetVars,
	})
	if !opts.Yes && !Confirm(in, out, "Type yes to restore: ") {
		return errors.New("aborted; nothing was changed")
	}
	return restore(ctx, engine, workDir, snap.ID, out)
}

func restore(ctx context.Context, engine *lifecycle.Engine, workDir, snapshotID string, out io.Writer) error {
	st, err := state.Open(workDir)
	if err != nil {
		return err
	}
	unlock, err := st.TryLock(lockName)
	if err != nil {
		return fmt.Errorf("another recover uses %s: %w", workDir, err)
	}
	defer unlock()
	if err = os.MkdirAll(engine.RestoreDir, 0o700); err != nil {
		return err
	}

	res := engine.Restore(ctx, lifecycle.RestoreRequest{
		RunID: uuid.Must(uuid.NewV7()).String(), SnapshotID: snapshotID, InPlace: true, Sources: nil,
	})
	for _, w := range res.Warnings {
		fmt.Fprintln(out, "warning:", w)
	}
	if !res.OK {
		return fmt.Errorf(
			"restore failed at %s: %w (restored files are in %s)",
			res.FailedStep,
			res.Err,
			res.RestorePath,
		)
	}
	fmt.Fprintf(
		out,
		"restored %s, verified it and put it in place (restored copy in %s)\n",
		snapshotID,
		res.RestorePath,
	)
	return nil
}

// Confirm is true only when the operator types exactly "yes".
func Confirm(in io.Reader, out io.Writer, prompt string) bool {
	fmt.Fprint(out, prompt)
	line, _ := bufio.NewReader(in).ReadString('\n')
	return strings.TrimSpace(line) == "yes"
}

func openKit(kitPath, identityPath string) (seal.RecoveryKit, error) {
	ids, err := seal.LoadIdentities(identityPath)
	if err != nil {
		return seal.RecoveryKit{}, err
	}
	armored, err := os.ReadFile(kitPath)
	if err != nil {
		return seal.RecoveryKit{}, fmt.Errorf("kit: %w", err)
	}
	var kit seal.RecoveryKit
	if err = seal.Open(string(armored), &kit, ids...); err != nil {
		return seal.RecoveryKit{}, fmt.Errorf("kit: %w", err)
	}
	return kit, nil
}

func repoURL(kit seal.RecoveryKit, kind RepoKind) (string, error) {
	var url string
	switch kind {
	case RepoGateway:
		url = kit.GatewayRepository
		if url == "" {
			return "", errors.New("this recovery kit has no gateway repository (it was sealed before kits " +
				"carried one); use --repo storage or --repo copy, or reset the agent's enrollment for a new kit")
		}
	case RepoStorage:
		url = kit.Repository
	case RepoCopy:
		url = kit.CopyRepository
	default:
		return "", fmt.Errorf("--repo %q: want gateway, storage or copy", kind)
	}
	if url == "" {
		return "", fmt.Errorf("this recovery kit has no %s repository", kind)
	}
	return url, nil
}

func agentSnapshots(ctx context.Context, rst Restic, agent string) ([]restic.Snapshot, error) {
	all, err := rst.Snapshots(ctx)
	if err != nil {
		return nil, err
	}
	var snaps []restic.Snapshot
	for _, s := range all {
		if s.Hostname == agent {
			snaps = append(snaps, s)
		}
	}
	slices.SortFunc(snaps, func(a, b restic.Snapshot) int { return a.Time.Compare(b.Time) })
	return snaps, nil
}

// pickSnapshot matches id as a prefix of the main repo's IDs. In the copy repo those are the
// snapshots' Original IDs.
func pickSnapshot(snaps []restic.Snapshot, id string, kind RepoKind) (restic.Snapshot, error) {
	if len(snaps) == 0 {
		return restic.Snapshot{}, errors.New("the repo has no snapshots of this agent")
	}
	if id == Latest {
		return snaps[len(snaps)-1], nil
	}
	if id == "" {
		return restic.Snapshot{}, errors.New("--snapshot is required")
	}
	var found []restic.Snapshot
	for _, s := range snaps {
		mainID := s.ID
		if kind == RepoCopy && s.Original != "" {
			mainID = s.Original
		}
		if strings.HasPrefix(mainID, id) {
			found = append(found, s)
		}
	}
	switch len(found) {
	case 0:
		return restic.Snapshot{}, fmt.Errorf("no snapshot %s of this agent in the %s repo", id, kind)
	case 1:
		return found[0], nil
	default:
		return restic.Snapshot{}, fmt.Errorf("snapshot %s is ambiguous; give more of the ID", id)
	}
}

func manifestPath(s restic.Snapshot) (string, bool) {
	i := slices.IndexFunc(s.Paths, func(p string) bool { return filepath.Base(p) == manifest.FileName })
	if i < 0 {
		return "", false
	}
	return s.Paths[i], true
}

func printSnapshots(out io.Writer, snaps []restic.Snapshot) error {
	w := tabwriter.NewWriter(out, 0, 0, columnPad, ' ', 0)
	fmt.Fprintln(w, "ID\tORIGINAL\tTIME\tHOST\tMANIFEST")
	for _, s := range snaps {
		_, has := manifestPath(s)
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
			s.ID, s.Original, s.Time.Format(timeLayout), s.Hostname, map[bool]string{true: "yes", false: "no"}[has])
	}
	return w.Flush()
}

func readManifest(
	ctx context.Context,
	rst Restic,
	snap restic.Snapshot,
	cfg overrides,
	stagingDir string,
) (manifest.Manifest, error) {
	path, ok := manifestPath(snap)
	if !ok {
		if cfg.Sources == nil {
			return manifest.Manifest{}, fmt.Errorf(
				"snapshot %s has no manifest (made by an older agent); pass --config with every source", snap.ShortID)
		}
		return manifest.Manifest{
			Version: manifest.CurrentVersion, Agent: snap.Hostname, AgentVersion: "", StagingDir: stagingDir,
			Sources: nil, Hooks: manifest.RestoreHooks{PreRestore: nil, PostRestore: nil},
		}, nil
	}
	b, err := rst.Dump(ctx, snap.ID, path)
	if err != nil {
		return manifest.Manifest{}, err
	}
	return manifest.Decode(b)
}

var rcloneRemote = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// checkKitRepository refuses repository strings that make restic run a program of the
// kit's choosing (rclone connection strings, sftp commands) before restic sees them.
func checkKitRepository(repo string, kind RepoKind) error {
	if strings.HasPrefix(repo, "rest:http://") || strings.HasPrefix(repo, "rest:https://") {
		return nil
	}
	if kind == RepoGateway {
		return fmt.Errorf("the kit's gateway repository must be rest:http(s)://, got %s", redactRepo(repo))
	}
	if filepath.IsAbs(repo) {
		return nil
	}
	if rest, ok := strings.CutPrefix(repo, "rclone:"); ok {
		remote, _, found := strings.Cut(rest, ":")
		if found && rcloneRemote.MatchString(remote) {
			return nil
		}
		return fmt.Errorf("the kit's %s repository %s: rclone needs a named remote, rclone:<remote>:<path>",
			kind, redactRepo(repo))
	}
	for _, prefix := range []string{"s3:", "b2:", "azure:", "gs:", "swift:"} {
		if strings.HasPrefix(repo, prefix) {
			return nil
		}
	}
	return fmt.Errorf("the kit's %s repository %s uses a backend recover does not accept", kind, redactRepo(repo))
}

func redactRepo(repo string) string {
	if backend, _, ok := strings.Cut(repo, ":"); ok {
		return strconv.Quote(backend + ":…")
	}
	return "(a relative path)"
}
