// Package testdb gives integration tests a migrated SQLite database in a temp directory.
package testdb

import (
	"database/sql"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/google/uuid"

	"backuperrr/controller/internal/db/conn"
	"backuperrr/controller/internal/db/migration"
	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/pkg/token"
)

const defaultMaxAge = 3 * time.Hour

// Open migrates a fresh database and closes it when the test ends.
func Open(t testing.TB) *sql.DB {
	t.Helper()
	url := "file:" + filepath.Join(t.TempDir(), "controller.db")
	m, cleanup, err := migration.NewSQLite(t.Context(), url, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		cleanup()
		t.Fatalf("migrate: %v", err)
	}
	cleanup()
	conn, err := conn.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// CreateAgent inserts a pending agent with an hourly policy and returns its ID and token.
func CreateAgent(t testing.TB, conn *sql.DB, name string) (string, string) {
	t.Helper()
	q := db.New(conn)
	id := uuid.Must(uuid.NewV7()).String()
	tok, err := token.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if err = q.CreateAgent(
		t.Context(),
		db.CreateAgentParams{ID: id, Name: name, TokenHash: token.Hash(tok)},
	); err != nil {
		t.Fatal(err)
	}
	err = q.CreatePolicy(t.Context(), db.CreatePolicyParams{
		ID: uuid.Must(uuid.NewV7()).String(), AgentID: id, Version: 1, Schedule: "0 * * * *",
		MaxAgeSeconds: int64(defaultMaxAge.Seconds()), Enabled: 1,
		KeepWithinSeconds: nil, KeepDaily: nil, KeepWeekly: nil, KeepMonthly: nil,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id, tok
}

// MakeReady enrolls the agent and delivers credentials version 1 at readyAt.
func MakeReady(t testing.TB, conn *sql.DB, agentID string, readyAt time.Time) {
	t.Helper()
	q := db.New(conn)
	at := readyAt.Unix()
	err := q.UpdateAgentEnroll(t.Context(), db.UpdateAgentEnrollParams{
		PublicKey: new(
			"age1test",
		),
		KeyFingerprint: new("fp"),
		Now:            &at,
		Hostname:       new("h"),
		AgentVersion:   new("1"),
		ID:             agentID,
	})
	if err != nil {
		t.Fatal(err)
	}
	n, err := q.UpdateAgentProvisioned(t.Context(), db.UpdateAgentProvisionedParams{
		SealedCredentials: new("sealed"), CredentialsVersion: 1, ReadyAt: &at, ID: agentID,
	})
	if err != nil || n != 1 {
		t.Fatalf("provision agent: %d, %v", n, err)
	}
}
