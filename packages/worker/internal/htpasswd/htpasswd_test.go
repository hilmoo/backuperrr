package htpasswd_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"backuperrr/worker/internal/htpasswd"
)

const otherLine = "other:$2y$05$keep"

func setup(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "htpasswd")
	if err := os.WriteFile(path, []byte(otherLine+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func lines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestSetKeepsOtherLinesAndReplacesOnlyTheUser(t *testing.T) {
	t.Parallel()
	path := setup(t)
	if err := htpasswd.Set(path, "dev", "first"); err != nil {
		t.Fatal(err)
	}
	if err := htpasswd.Set(path, "dev", "second"); err != nil {
		t.Fatal(err)
	}
	got := lines(t, path)
	if len(got) != 2 || got[0] != otherLine || !strings.HasPrefix(got[1], "dev:") {
		t.Fatalf("lines = %q", got)
	}
	if bcrypt.CompareHashAndPassword([]byte(strings.TrimPrefix(got[1], "dev:")), []byte("second")) != nil {
		t.Error("dev's line does not hold the newest password")
	}
}

func TestRemoveKeepsOtherLines(t *testing.T) {
	t.Parallel()
	path := setup(t)
	if err := htpasswd.Set(path, "dev", "pw"); err != nil {
		t.Fatal(err)
	}
	if err := htpasswd.Remove(path, "dev"); err != nil {
		t.Fatal(err)
	}
	if got := lines(t, path); len(got) != 1 || got[0] != otherLine {
		t.Errorf("after Remove: %q", got)
	}
}

func TestRejectsUsersThatAreNotAgentNames(t *testing.T) {
	t.Parallel()
	path := setup(t)
	for _, user := range []string{"", "a", "evil\rline", "x:y", "x\ny", "../x", "Dev"} {
		if err := htpasswd.Set(path, user, "pw"); !errors.Is(err, htpasswd.ErrInvalidUser) {
			t.Errorf("Set(%q) = %v, want ErrInvalidUser", user, err)
		}
		if err := htpasswd.Remove(path, user); !errors.Is(err, htpasswd.ErrInvalidUser) {
			t.Errorf("Remove(%q) = %v, want ErrInvalidUser", user, err)
		}
	}
	if got := lines(t, path); len(got) != 1 || got[0] != otherLine {
		t.Errorf("lines = %q", got)
	}
}
