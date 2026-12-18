package helper_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"backuperrr/controller/internal/db/conn"
	"backuperrr/controller/internal/helper"
)

var (
	errNotFound = errors.New("not found")
	errConflict = errors.New("conflict")
)

func TestMapDBError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	db, err := conn.Open(ctx, "file:"+t.TempDir()+"/test.db")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err = db.ExecContext(ctx, `CREATE TABLE t (name TEXT UNIQUE)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO t VALUES ('a')`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	_, uniqueErr := db.ExecContext(ctx, `INSERT INTO t VALUES ('a')`)
	noRowsErr := db.QueryRowContext(ctx, `SELECT name FROM t WHERE name = 'b'`).Scan(new(string))

	tests := []struct {
		name string
		err  error
		want error
	}{
		{"nil stays nil", nil, nil},
		{"no rows is not found", noRowsErr, errNotFound},
		{"unique violation is conflict", uniqueErr, errConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := helper.MapDBError(tt.err, "test", errNotFound, errConflict)
			if tt.want == nil {
				if got != nil {
					t.Fatalf("got %v, want nil", got)
				}
				return
			}
			if !errors.Is(got, tt.want) || !errors.Is(got, tt.err) {
				t.Errorf("got %v, want it to wrap %v and the original", got, tt.want)
			}
		})
	}

	if got := helper.MapDBError(sql.ErrConnDone, "test", errNotFound, errConflict); errors.Is(got, errNotFound) ||
		errors.Is(got, errConflict) {
		t.Errorf("other error mapped to a sentinel: %v", got)
	}
}
