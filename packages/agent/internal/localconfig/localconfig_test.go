package localconfig_test

import (
	"strings"
	"testing"

	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/driver/files"
	"backuperrr/agent/internal/driver/postgres"
	"backuperrr/agent/internal/driver/sqlite"
	"backuperrr/agent/internal/driver/vaultwarden"
	"backuperrr/agent/internal/localconfig"
)

func drivers() driver.Registry {
	return driver.Registry{
		"files":       files.New,
		"sqlite":      sqlite.New,
		"postgres":    postgres.New,
		"vaultwarden": vaultwarden.New,
	}
}

const valid = `
schedule: "15 * * * *"
restore_dir: /restore
sources:
  - name: db
    driver: sqlite
    sqlite: { path: /data/app.sqlite3 }
  - name: files
    driver: files
    files:
      paths: [/data/uploads]
      excludes: ["*.tmp"]
  - name: dump
    driver: postgres
    postgres:
      host: ${PGHOST}
      user: app
      database: app
      password: ${PGPASSWORD}
hooks:
  pre_backup:
    - run: ["/usr/local/bin/maintenance", "on"]
      timeout: 30s
`

func TestParseValidConfig(t *testing.T) {
	t.Parallel()

	cfg, err := localconfig.Parse([]byte(valid), drivers())
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if len(cfg.Sources) != 3 || cfg.KeepRestores != 1 || len(cfg.Hooks.PreBackup) != 1 {
		t.Fatalf("cfg = %+v", cfg)
	}
	reported, hash, err := cfg.JSON()
	if err != nil || len(hash) != 64 {
		t.Fatalf("JSON() = %q, %q, %v", reported, hash, err)
	}
	if !strings.Contains(reported, "${PGPASSWORD}") {
		t.Errorf("reported config %s should keep ${PGPASSWORD} unexpanded", reported)
	}
	again, _ := localconfig.Parse([]byte(valid), drivers())
	if _, hash2, _ := again.JSON(); hash2 != hash {
		t.Error("config hash is not stable")
	}
}

func TestParseRejects(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ yaml, want string }{
		"unknown top-level field": {
			yaml: "schedule: '@daily'\nrestore_dir: /restore\napp: x\nsources: []\n", want: "field app not found",
		},
		"unknown source field": {
			yaml: "schedule: '@daily'\nrestore_dir: /restore\nsources:\n  - {name: a, driver: files, files: {paths: [/d]}, sqlite: {}}\n",
			want: `unknown field "sqlite"`,
		},
		"unknown driver field": {
			yaml: "schedule: '@daily'\nrestore_dir: /restore\nsources:\n  - {name: a, driver: files, files: {paths: [/d], nope: 1}}\n",
			want: "field nope not found",
		},
		"restore dir inside live data": {
			yaml: "schedule: '@daily'\nrestore_dir: /data/restore\nsources:\n  - {name: a, driver: files, files: {paths: [/data]}}\n",
			want: "overlaps",
		},
		"duplicate source names": {
			yaml: "schedule: '@daily'\nrestore_dir: /restore\nsources:\n" +
				"  - {name: a, driver: files, files: {paths: [/d]}}\n  - {name: a, driver: files, files: {paths: [/e]}}\n",
			want: "used twice",
		},
		"unknown driver": {
			yaml: "schedule: '@daily'\nrestore_dir: /restore\nsources:\n  - {name: a, driver: nfs, nfs: {}}\n",
			want: `unknown driver "nfs"`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := localconfig.Parse([]byte(tc.yaml), drivers())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Parse() error = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}
