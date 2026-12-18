package conn_test

import (
	"strings"
	"testing"

	"backuperrr/controller/internal/db/conn"
)

func TestDSN(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"file:../data/x.db":  "file:../data/x.db?",
		"sqlite:./x.db":      "file:./x.db?",
		"/var/lib/x.db":      "file:/var/lib/x.db?",
		"file:x.db?mode=rwc": "file:x.db?mode=rwc&",
	}
	for in, prefix := range tests {
		if got := conn.DSN(in); !strings.HasPrefix(got, prefix) || !strings.Contains(got, "foreign_keys(1)") {
			t.Errorf("DSN(%q) = %q, want prefix %q with pragmas", in, got, prefix)
		}
	}
}
