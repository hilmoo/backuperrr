//go:build e2e

package e2e_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	modelsv1 "proto/models/v1"

	"backuperrr/e2e/harness"
)

func assertTree(t *testing.T, what string, got, want harness.Tree) {
	t.Helper()
	for _, p := range slices.Sorted(maps.Keys(want)) {
		g, ok := got[p]
		switch {
		case !ok:
			t.Errorf("%s: %s missing", what, p)
		case g != want[p]:
			t.Errorf("%s: %s = %+v, want %+v", what, p, g, want[p])
		}
	}
	for _, p := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[p]; !ok {
			t.Errorf("%s: unexpected %s", what, p)
		}
	}
}

func without(tree harness.Tree, paths ...string) harness.Tree {
	out := maps.Clone(tree)
	for _, p := range paths {
		delete(out, p)
	}
	return out
}

func requireContains(t *testing.T, what, s string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(s, w) {
			t.Errorf("%s lacks %q:\n%s", what, w, s)
		}
	}
}

func agentYAML(sources string) string {
	return "schedule: \"0 3 1 1 *\"\nrestore_dir: /restore\nsources:\n" + sources
}

type step struct {
	name string
	run  func(t *testing.T)
}

// inOrder runs steps as subtests, one after another, and stops at the first that fails: each
// step builds on the state the earlier ones left.
func inOrder(t *testing.T, steps ...step) {
	t.Helper()
	for _, s := range steps {
		if !t.Run(s.name, s.run) {
			t.FailNow()
		}
	}
}

func assertTags(t *testing.T, snap *modelsv1.SnapshotModelBase, tags ...string) {
	t.Helper()
	for _, tag := range tags {
		if !slices.Contains(snap.GetTags(), tag) {
			t.Errorf("snapshot tags %q lack %q", snap.GetTags(), tag)
		}
	}
}

// assertNoSwapLeftovers checks parent for the temporary names an in-place restore swaps name with.
func assertNoSwapLeftovers(t *testing.T, parent harness.Tree, name string) {
	t.Helper()
	for _, leftover := range []string{name + ".restore-tmp", name + ".restore-old"} {
		if _, ok := parent[leftover]; ok {
			t.Errorf("in-place restore left %s behind", leftover)
		}
	}
}
