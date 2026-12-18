//go:build e2e

package e2e_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tc "github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	modelsv1 "proto/models/v1"

	"backuperrr/e2e/harness"
)

const (
	vaultwardenPort   = "8443"
	vaultwardenSource = `  - name: vault
    driver: vaultwarden
    vaultwarden: { data_folder: /data }
`
	vaultwardenStaging   = "staging/vault/db.sqlite3"
	vaultwardenEmail     = "e2e@example.test"
	vaultwardenMaster    = "backuperrr e2e master password"
	itemPasswordOriginal = "original item password"
	itemPasswordChanged  = "changed item password"
	vaultwardenUser      = "1000:1000"
	certValidity         = 24 * time.Hour
	stopTimeout          = 30 * time.Second
	aliasIDBytes         = 3
	vaultwardenPageSize  = 4096
	corruptPage          = 3
	fillerRows           = 200
)

type vaultwarden struct {
	alias     string
	volume    string
	out       string
	container *tc.DockerContainer
}

// newVaultwardenVolume seeds TLS files, which Vaultwarden needs to serve the web vault on a
// secure origin, and a config.json so there is one to back up. A volume with content also keeps
// Docker from copying the image's root-owned /data over it on first mount.
func newVaultwardenVolume(t *testing.T, alias string) string {
	t.Helper()
	cert, key := selfSignedCert(t, alias)
	vol := stack.NewVolume(t, "vaultwarden")
	stack.SeedVolume(t, vol, harness.Seed{
		Files: []harness.File{
			{Path: "tls/cert.pem", Content: cert, Mode: plainMode},
			{Path: "tls/key.pem", Content: key, Mode: plainMode},
			{Path: "config.json", Content: []byte(`{"invitation_org_name":"backuperrr e2e"}`), Mode: plainMode},
		},
		Script: "",
	})
	return vol
}

// startVaultwarden runs Vaultwarden as uid 1000, the agent's uid, so the agent can read
// rsa_key.pem. Login rate limiting is relaxed because every client command logs in.
func startVaultwarden(t *testing.T, alias, vol, out string) *vaultwarden {
	t.Helper()
	c := stack.Start(t, harness.ContainerSpec{
		Image: harness.VaultwardenImage, Entrypoint: nil, Cmd: nil,
		Env: map[string]string{
			"DOMAIN":                    "https://" + alias + ":" + vaultwardenPort,
			"ROCKET_PORT":               vaultwardenPort,
			"ROCKET_TLS":                `{certs="/data/tls/cert.pem",key="/data/tls/key.pem"}`,
			"SIGNUPS_ALLOWED":           "true",
			"LOGIN_RATELIMIT_MAX_BURST": "1000",
			"LOGIN_RATELIMIT_SECONDS":   "1",
		},
		Mounts:       []harness.Mount{{Volume: vol, Target: "/data", ReadOnly: false}},
		User:         vaultwardenUser,
		Aliases:      []string{alias},
		ExposedPorts: []string{vaultwardenPort + "/tcp"},
		WaitFor: wait.ForHTTP("/alive").WithPort(vaultwardenPort+"/tcp").
			WithTLS(true, &tls.Config{InsecureSkipVerify: true}),
	})
	return &vaultwarden{alias: alias, volume: vol, out: out, container: c}
}

func newVaultwarden(t *testing.T) *vaultwarden {
	t.Helper()
	alias := "vaultwarden-" + harness.RandomHex(aliasIDBytes)
	return startVaultwarden(t, alias, newVaultwardenVolume(t, alias), clientOut(t))
}

// clientOut is the client's /out volume; its Playwright traces are copied out when the test fails.
func clientOut(t *testing.T) string {
	t.Helper()
	out := stack.NewVolume(t, "vaultwarden-client")
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		ctx := context.WithoutCancel(t.Context())
		tree, err := stack.VolumeTree(ctx, out)
		if err != nil {
			t.Logf("copy client traces: %v", err)
			return
		}
		dir := t.ArtifactDir()
		for name, e := range tree {
			if !strings.HasSuffix(name, ".zip") {
				continue
			}
			if err = os.WriteFile(filepath.Join(dir, name), []byte(e.Content), 0o600); err != nil {
				t.Logf("copy client trace %s: %v", name, err)
			}
		}
		t.Logf("client traces (open with npx playwright show-trace): %s", dir)
	})
	return out
}

func (v *vaultwarden) stop(t *testing.T) {
	t.Helper()
	timeout := stopTimeout
	if err := v.container.Stop(t.Context(), &timeout); err != nil {
		t.Fatal(err)
	}
}

func (v *vaultwarden) start(t *testing.T) {
	t.Helper()
	if err := v.container.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
}

type clientResult struct {
	Password         *string `json:"password"`
	AttachmentSHA256 *string `json:"attachment_sha256"`
}

// client runs one vaultwarden-client command against v and fails the test unless it succeeds.
func (v *vaultwarden) client(t *testing.T, command, itemPassword string) clientResult {
	t.Helper()
	out := stack.Script(t, harness.ContainerSpec{
		Image: harness.VaultwardenClientImage(), Entrypoint: nil, Cmd: nil,
		Env: map[string]string{
			"VAULTWARDEN_URL":      "https://" + v.alias + ":" + vaultwardenPort,
			"VAULTWARDEN_EMAIL":    vaultwardenEmail,
			"VAULTWARDEN_PASSWORD": vaultwardenMaster,
			"ITEM_PASSWORD":        itemPassword,
		},
		Mounts: []harness.Mount{{Volume: v.out, Target: "/out", ReadOnly: false}},
		User:   "", Aliases: nil, ExposedPorts: nil, WaitFor: nil,
	}, "vaultwarden-client "+command)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var res clientResult
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &res); err != nil {
		t.Fatalf("vaultwarden-client %s printed no JSON result: %v\n%s", command, err, out)
	}
	return res
}

func (v *vaultwarden) assertItem(t *testing.T, wantPassword string, wantSHA256 *string) {
	t.Helper()
	got := v.client(t, "check", "")
	if got.Password == nil || *got.Password != wantPassword {
		t.Errorf("item password = %v, want %q", deref(got.Password), wantPassword)
	}
	if deref(got.AttachmentSHA256) != deref(wantSHA256) {
		t.Errorf("attachment sha256 = %v, want %v", deref(got.AttachmentSHA256), deref(wantSHA256))
	}
}

func deref(s *string) string {
	if s == nil {
		return "<none>"
	}
	return *s
}

func selfSignedCert(t *testing.T, host string) ([]byte, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: host},
		DNSNames:     []string{host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(certValidity),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
}

func newVaultwardenAgent(t *testing.T, vol string) *harness.Agent {
	t.Helper()
	return stack.NewAgent(t, harness.AgentSpec{
		Image:  harness.AgentImage(),
		Config: agentYAML(vaultwardenSource),
		Env:    nil,
		Mounts: []harness.Mount{{Volume: vol, Target: "/data", ReadOnly: true}},
	})
}

func recoverSpec(snapshot, vol string, yes bool) harness.RecoverSpec {
	return harness.RecoverSpec{
		Snapshot: snapshot, Root: "", Env: nil, Args: nil,
		Mounts: []harness.Mount{{Volume: vol, Target: "/data", ReadOnly: false}},
		User:   vaultwardenUser, Yes: yes,
	}
}

func TestVaultwarden(t *testing.T) {
	t.Parallel()
	vw := newVaultwarden(t)
	var (
		a          *harness.Agent
		snap       *modelsv1.SnapshotModelBase
		attachment *string
	)

	inOrder(t,
		step{"seed", func(t *testing.T) {
			vw.client(t, "register", "")
			attachment = vw.client(t, "seed", itemPasswordOriginal).AttachmentSHA256
			if attachment == nil {
				t.Fatal("seed reported no attachment")
			}
		}},
		step{"backup while running", func(t *testing.T) {
			a = newVaultwardenAgent(t, vw.volume)
			snap = a.WaitSnapshot(t, a.RunNowAndWait(t))
			restore := a.RestoreAndWait(t, snap.GetSnapshotId())
			assertVaultwardenCopy(t, a.Tree(t, restore.GetRestorePath()))
		}},
		step{"mutate", func(t *testing.T) {
			vw.client(t, "mutate", itemPasswordChanged)
			vw.assertItem(t, itemPasswordChanged, nil)
		}},
		step{"recover", func(t *testing.T) {
			vw.stop(t)
			stack.SeedVolume(t, vw.volume, harness.Seed{Files: nil, Script: "echo stale > db.sqlite3-wal"})
			plan := a.Recover(t, recoverSpec(snap.GetSnapshotId(), vw.volume, false))
			if plan.Code == 0 {
				t.Errorf("recover without --yes exited 0:\n%s", plan.Output)
			}
			requireContains(t, "recover plan", plan.Output,
				"Vaultwarden must be stopped", "replace /data/db.sqlite3", "/data/attachments", "/data/rsa_key.pem")
			rec := a.Recover(t, recoverSpec(snap.GetSnapshotId(), vw.volume, true))
			if rec.Code != 0 {
				t.Fatalf("recover exited %d:\n%s", rec.Code, rec.Output)
			}
		}},
		step{"after restore", func(t *testing.T) {
			vw.start(t)
			vw.client(t, "check-session", "")
			vw.assertItem(t, itemPasswordOriginal, attachment)
		}},
		step{"recover onto an empty volume", func(t *testing.T) {
			alias := "vaultwarden-new-" + harness.RandomHex(aliasIDBytes)
			vol := newVaultwardenVolume(t, alias)
			rec := a.Recover(t, recoverSpec(snap.GetSnapshotId(), vol, true))
			if rec.Code != 0 {
				t.Fatalf("recover exited %d:\n%s", rec.Code, rec.Output)
			}
			startVaultwarden(t, alias, vol, vw.out).assertItem(t, itemPasswordOriginal, attachment)
		}},
	)
}

// assertVaultwardenCopy checks a restore folder holds what the driver backs up, and nothing else
// from the data folder.
func assertVaultwardenCopy(t *testing.T, tree harness.Tree) {
	t.Helper()
	for _, p := range []string{vaultwardenStaging, "data/config.json", "data/rsa_key.pem"} {
		if _, ok := tree[p]; !ok {
			t.Errorf("restored copy lacks %s", p)
		}
	}
	files := 0
	for p, e := range tree {
		if strings.HasPrefix(p, "data/attachments/") && e.Mode.IsRegular() {
			files++
		}
	}
	if files != 1 {
		t.Errorf("restored copy has %d attachment files, want 1", files)
	}
	for _, p := range []string{"data/sends", "data/icon_cache", "data/tls", "data/db.sqlite3"} {
		if _, ok := tree[p]; ok {
			t.Errorf("restored copy has %s", p)
		}
	}
}

type vaultAttachment struct{ cipher, id string }

// syntheticVault builds a db.sqlite3 with Vaultwarden's attachments table and fillerRows rows in
// another table, so the file spans several pages.
func syntheticVault(t *testing.T, attachments ...vaultAttachment) []byte {
	t.Helper()
	file := filepath.Join(t.TempDir(), "db.sqlite3")
	db, err := sql.Open("sqlite", "file:"+file)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		"PRAGMA journal_mode=WAL",
		`CREATE TABLE attachments (id TEXT PRIMARY KEY, cipher_uuid TEXT NOT NULL, file_name TEXT NOT NULL,
			file_size BIGINT NOT NULL, akey TEXT)`,
		"CREATE TABLE filler (v TEXT)",
	}
	for _, a := range attachments {
		stmts = append(stmts, "INSERT INTO attachments VALUES ('"+a.id+"', '"+a.cipher+"', 'f', 1, NULL)")
	}
	for range fillerRows {
		stmts = append(stmts, "INSERT INTO filler VALUES (hex(randomblob(64)))")
	}
	for _, s := range stmts {
		if _, err = db.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestVaultwardenMissingAttachment(t *testing.T) {
	t.Parallel()
	vol := stack.NewVolume(t, "vaultwarden")
	stack.SeedVolume(t, vol, harness.Seed{
		Files: []harness.File{
			{
				Path:    "db.sqlite3",
				Content: syntheticVault(t, vaultAttachment{"c1", "kept"}, vaultAttachment{"c1", "lost"}),
				Mode:    plainMode,
			},
			{Path: "attachments/c1/kept", Content: []byte("kept"), Mode: plainMode},
		},
		Script: "",
	})
	a := newVaultwardenAgent(t, vol)

	snap := a.WaitSnapshot(t, a.RunNowAndWait(t))
	run := a.Restore(t, snap.GetSnapshotId())
	if run.GetStatus() != modelsv1.DbSchemaRunStatus_DB_SCHEMA_RUN_STATUS_FAILED {
		t.Fatalf("restore run %s: status %s, want failed", run.GetId(), run.GetStatus())
	}
	assertFailedAt(t, run, modelsv1.DbSchemaRunFailedStep_DB_SCHEMA_RUN_FAILED_STEP_VERIFY_RESTORE, "lost")
	if strings.Contains(run.GetError(), "kept") {
		t.Errorf("error names the attachment that is present: %s", run.GetError())
	}
}

func TestVaultwardenFailures(t *testing.T) {
	t.Parallel()
	vol := stack.NewVolume(t, "vaultwarden")
	stack.SeedVolume(t, vol, harness.Seed{
		Files:  []harness.File{{Path: "config.json", Content: []byte("{}"), Mode: plainMode}},
		Script: "",
	})
	a := newVaultwardenAgent(t, vol)

	inOrder(t,
		step{"no database", func(t *testing.T) {
			run := a.RunNowExpectFailure(t)
			assertFailedAt(t, run, modelsv1.DbSchemaRunFailedStep_DB_SCHEMA_RUN_FAILED_STEP_VALIDATE, "database")
		}},
		step{"corrupt database", func(t *testing.T) {
			db := syntheticVault(t)
			if len(db) < (corruptPage+1)*vaultwardenPageSize {
				t.Fatalf("database has %d bytes, too few to corrupt page %d", len(db), corruptPage)
			}
			page := db[(corruptPage-1)*vaultwardenPageSize : corruptPage*vaultwardenPageSize]
			for i := range page {
				page[i] = 0xff
			}
			stack.SeedVolume(t, vol, harness.Seed{
				Files:  []harness.File{{Path: "db.sqlite3", Content: db, Mode: plainMode}},
				Script: "",
			})
			run := a.RunNowExpectFailure(t)
			assertFailedAt(t, run, modelsv1.DbSchemaRunFailedStep_DB_SCHEMA_RUN_FAILED_STEP_VERIFY, "integrity_check")
		}},
	)
}

func TestVaultwardenRejectsPostgres(t *testing.T) {
	t.Parallel()
	spec := harness.AgentSpec{
		Image: harness.AgentImage(),
		Config: agentYAML("  - name: vault\n    driver: vaultwarden\n" +
			"    vaultwarden: {data_folder: /data, database_url: 'postgresql://vw:secret@db/vw'}\n"),
		Env:    nil,
		Mounts: nil,
	}
	for _, cmd := range [][]string{{"check-config"}, {"run"}} {
		code, out := stack.RunOnce(t, spec, cmd...)
		if code == 0 {
			t.Errorf("backup-agent %s with a postgres database_url exited 0:\n%s", cmd[0], out)
		}
		requireContains(t, "backup-agent "+cmd[0], out, "only SQLite", "postgres driver", "files source")
		if strings.Contains(out, "secret") {
			t.Errorf("backup-agent %s prints the database password:\n%s", cmd[0], out)
		}
	}
}
