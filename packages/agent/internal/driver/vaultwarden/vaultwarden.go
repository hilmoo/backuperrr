package vaultwarden

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"backuperrr/agent/internal/driver/files"
	"backuperrr/agent/internal/driver/sqlite"
	"backuperrr/agent/internal/lifecycle"
)

// Config fields are named after Vaultwarden's environment variables and default the way
// Vaultwarden derives them from DATA_FOLDER.
type Config struct {
	DataFolder        string `yaml:"data_folder"`
	DatabaseURL       string `yaml:"database_url"`
	AttachmentsFolder string `yaml:"attachments_folder"`
	SendsFolder       string `yaml:"sends_folder"`
	RSAKeyFilename    string `yaml:"rsa_key_filename"`
	ConfigFile        string `yaml:"config_file"`
	IncludeSends      bool   `yaml:"include_sends"`
}

type Source struct {
	lifecycle.Base

	cfg      Config
	database string
}

var (
	_ lifecycle.Source           = (*Source)(nil)
	_ lifecycle.LivePaths        = (*Source)(nil)
	_ lifecycle.RestoreDescriber = (*Source)(nil)
)

func New(decode func(v any) error) (lifecycle.Source, error) {
	var cfg Config
	if err := decode(&cfg); err != nil {
		return nil, err
	}
	database, err := cfg.resolve()
	if err != nil {
		return nil, fmt.Errorf("vaultwarden: %w", err)
	}
	return &Source{Base: lifecycle.Base{}, cfg: cfg, database: database}, nil
}

func (c *Config) resolve() (string, error) {
	if c.DataFolder == "" {
		return "", errors.New("data_folder is required")
	}
	database, err := databasePath(c.DatabaseURL)
	if err != nil {
		return "", err
	}
	derive := func(v *string, name string) {
		if *v == "" {
			*v = filepath.Join(c.DataFolder, name)
		}
	}
	derive(&database, "db.sqlite3")
	derive(&c.AttachmentsFolder, "attachments")
	derive(&c.SendsFolder, "sends")
	derive(&c.RSAKeyFilename, "rsa_key")
	derive(&c.ConfigFile, "config.json")

	var errs []error
	for _, f := range []struct{ name, value string }{
		{"data_folder", c.DataFolder},
		{"database_url", database},
		{"attachments_folder", c.AttachmentsFolder},
		{"sends_folder", c.SendsFolder},
		{"rsa_key_filename", c.RSAKeyFilename},
		{"config_file", c.ConfigFile},
	} {
		if !filepath.IsAbs(f.value) {
			errs = append(errs, fmt.Errorf("%s %q must be an absolute path", f.name, f.value))
		}
	}
	return database, errors.Join(errs...)
}

// databasePath accepts the SQLite forms of DATABASE_URL: a sqlite:// URL or a bare path.
func databasePath(url string) (string, error) {
	for _, scheme := range []string{"mysql:", "postgres:", "postgresql:"} {
		if strings.HasPrefix(url, scheme) {
			return "", fmt.Errorf("database_url %q: only SQLite is supported; back up the database "+
				"with the postgres driver and the data folder with a files source", redactURL(url))
		}
	}
	return strings.TrimPrefix(url, "sqlite://"), nil
}

func redactURL(url string) string {
	scheme, _, _ := strings.Cut(url, ":")
	return scheme + "://…"
}

// LivePaths lists every candidate path, present or not, so restores fetch whatever the snapshot has.
func (s *Source) LivePaths() []string {
	return append([]string{s.database}, s.optionalPaths()...)
}

func (s *Source) optionalPaths() []string {
	paths := []string{s.cfg.AttachmentsFolder, s.cfg.ConfigFile}
	// rsa_key.pem, and the key files older Vaultwarden versions wrote.
	for _, suffix := range []string{".pem", ".pub.pem", ".der", ".pub.der"} {
		paths = append(paths, s.cfg.RSAKeyFilename+suffix)
	}
	if s.cfg.IncludeSends {
		paths = append(paths, s.cfg.SendsFolder)
	}
	return paths
}

// Validate reads the database header instead of opening it with SQLite: on a read-only mount,
// SQLite cannot open a WAL database whose -shm a stopped Vaultwarden removed.
func (s *Source) Validate(context.Context) error {
	info, err := os.Stat(s.cfg.DataFolder)
	if err != nil {
		return fmt.Errorf("vaultwarden: data_folder: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("vaultwarden: data_folder %s is not a directory", s.cfg.DataFolder)
	}
	f, err := os.Open(s.database)
	if err != nil {
		return fmt.Errorf("vaultwarden: database: %w", err)
	}
	defer f.Close()
	header := make([]byte, len(sqliteHeader))
	if _, err = io.ReadFull(f, header); err != nil || string(header) != sqliteHeader {
		return fmt.Errorf("vaultwarden: database %s is not a SQLite database", s.database)
	}
	return nil
}

const sqliteHeader = "SQLite format 3\x00"

// PreBackup leaves out optional paths that do not exist yet, because restic fails on a missing path.
func (s *Source) PreBackup(ctx context.Context, b lifecycle.Backup) (lifecycle.Plan, error) {
	staged := s.stagedDatabase(b.Staging)
	if err := sqlite.Copy(ctx, s.database, staged); err != nil {
		return lifecycle.Plan{}, fmt.Errorf("vaultwarden: %w", err)
	}
	paths := []string{staged}
	for _, p := range s.optionalPaths() {
		ok, err := exists(p)
		if err != nil {
			return lifecycle.Plan{}, fmt.Errorf("vaultwarden: %w", err)
		}
		if ok {
			paths = append(paths, p)
		}
	}
	return lifecycle.Plan{Paths: paths, Excludes: nil, Tags: nil}, nil
}

func (s *Source) Verify(ctx context.Context, b lifecycle.Backup, _ lifecycle.Plan) error {
	if err := sqlite.IntegrityCheck(ctx, s.stagedDatabase(b.Staging)); err != nil {
		return fmt.Errorf("vaultwarden: %w", err)
	}
	return nil
}

// VerifyRestore fails when an attachment the database references is missing from the restored
// copy. Attachments are read after the database is copied, so one deleted in between is absent.
func (s *Source) VerifyRestore(ctx context.Context, r lifecycle.Restore) error {
	restored := r.PathFor(s.stagedDatabase(r.Staging))
	if err := sqlite.IntegrityCheck(ctx, restored); err != nil {
		return fmt.Errorf("vaultwarden: %w", err)
	}
	missing, err := s.missingAttachments(ctx, restored, r.PathFor(s.cfg.AttachmentsFolder))
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return fmt.Errorf("vaultwarden: %d attachment(s) in the database are missing from the snapshot: %s",
			len(missing), strings.Join(missing, ", "))
	}
	return nil
}

func (s *Source) missingAttachments(ctx context.Context, database, folder string) ([]string, error) {
	db, err := openReadOnly(database)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, "SELECT cipher_uuid, id FROM attachments ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("vaultwarden: list attachments: %w", err)
	}
	defer rows.Close()
	var missing []string
	for rows.Next() {
		var cipher, id string
		if err = rows.Scan(&cipher, &id); err != nil {
			return nil, fmt.Errorf("vaultwarden: list attachments: %w", err)
		}
		ok, statErr := exists(filepath.Join(folder, cipher, id))
		if statErr != nil {
			return nil, fmt.Errorf("vaultwarden: %w", statErr)
		}
		if !ok {
			missing = append(missing, id)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("vaultwarden: list attachments: %w", err)
	}
	return missing, nil
}

// PostRestore leaves live paths the snapshot does not have alone: orphan attachments are harmless.
func (s *Source) PostRestore(_ context.Context, r lifecycle.Restore) error {
	live := r.LivePath(s.database)
	if err := mkdirParent(live); err != nil {
		return err
	}
	if err := sqlite.SwapIn(r.PathFor(s.stagedDatabase(r.Staging)), live); err != nil {
		return fmt.Errorf("vaultwarden: %w", err)
	}
	for _, p := range s.optionalPaths() {
		from := r.PathFor(p)
		ok, err := exists(from)
		if err != nil {
			return fmt.Errorf("vaultwarden: %w", err)
		}
		if !ok {
			continue
		}
		live = r.LivePath(p)
		if err = mkdirParent(live); err != nil {
			return err
		}
		if err = files.SwapIn(from, live); err != nil {
			return fmt.Errorf("vaultwarden: put %s in place: %w", live, err)
		}
	}
	return nil
}

func (s *Source) DescribeRestore(r lifecycle.Restore) []string {
	lines := []string{
		"Vaultwarden must be stopped",
		fmt.Sprintf("replace %s, remove its -wal and -shm", r.LivePath(s.database)),
	}
	for _, p := range s.optionalPaths() {
		lines = append(lines, fmt.Sprintf("replace %s if the snapshot has it", r.LivePath(p)))
	}
	return lines
}

func (s *Source) stagedDatabase(staging string) string {
	return filepath.Join(staging, filepath.Base(s.database))
}

func openReadOnly(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("vaultwarden: open %s: %w", path, err)
	}
	return db, nil
}

func mkdirParent(path string) error {
	//nolint:gosec // G301: parents of live paths must stay readable by the apps that own them
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("vaultwarden: %w", err)
	}
	return nil
}

func exists(path string) (bool, error) {
	_, err := os.Lstat(path)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, err
	}
}
