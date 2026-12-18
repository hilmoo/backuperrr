package files_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"

	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/driver/files"
	"backuperrr/agent/internal/lifecycle"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newSource(t *testing.T, paths string) lifecycle.Source {
	t.Helper()
	var node yaml.Node
	if err := yaml.Unmarshal([]byte("paths: ["+paths+"]"), &node); err != nil {
		t.Fatal(err)
	}
	src, err := files.New(func(v any) error { return driver.StrictDecode(&node, v) })
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestPostRestoreReplacesLiveDirectory(t *testing.T) {
	t.Parallel()
	live := filepath.Join(t.TempDir(), "uploads")
	restored := t.TempDir()
	write(t, filepath.Join(live, "new.txt"), "junk")
	write(t, filepath.Join(restored, live, "old.txt"), "kept")

	src := newSource(t, live)
	r := lifecycle.Restore{
		RunID:      "r",
		SnapshotID: "s",
		Restored:   restored,
		Staging:    "/staging/files",
		InPlace:    true,
		Root:       "",
	}
	if err := src.VerifyRestore(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if err := src.PostRestore(t.Context(), r); err != nil {
		t.Fatalf("PostRestore() error = %v", err)
	}

	b, err := os.ReadFile(filepath.Join(live, "old.txt"))
	if err != nil || string(b) != "kept" {
		t.Errorf("old.txt = %q, %v", b, err)
	}
	if _, err = os.Stat(filepath.Join(live, "new.txt")); !os.IsNotExist(err) {
		t.Error("files added after the snapshot survived the restore")
	}
}

func TestPostRestoreUnderRootCreatesMissingParents(t *testing.T) {
	t.Parallel()
	live := "/srv/app/uploads"
	restored := t.TempDir()
	root := filepath.Join(t.TempDir(), "clean")
	write(t, filepath.Join(restored, live, "a.txt"), "kept")

	src := newSource(t, live)
	r := lifecycle.Restore{
		RunID:      "r",
		SnapshotID: "s",
		Restored:   restored,
		Staging:    "/staging/files",
		InPlace:    true,
		Root:       root,
	}
	if err := src.PostRestore(t.Context(), r); err != nil {
		t.Fatalf("PostRestore() error = %v", err)
	}
	b, err := os.ReadFile(filepath.Join(root, live, "a.txt"))
	if err != nil || string(b) != "kept" {
		t.Errorf("a.txt = %q, %v", b, err)
	}
	want := []string{"replace " + filepath.Join(root, live) + " with the snapshot's " + live}
	if got := src.(lifecycle.RestoreDescriber).DescribeRestore(r); !slices.Equal(got, want) {
		t.Errorf("DescribeRestore() = %q, want %q", got, want)
	}
}
