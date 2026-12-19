package names_test

import (
	"strings"
	"testing"

	"backuperrr/pkg/names"
)

func TestValidAgent(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]bool{
		"dev":                   true,
		"web-1":                 true,
		"a1":                    true,
		strings.Repeat("a", 63): true,
		"a":                     false,
		"-x":                    false,
		"../x":                  false,
		"x/y":                   false,
		"X":                     false,
		"evil\rline":            false,
		"web_1":                 false,
		"":                      false,
		strings.Repeat("a", 64): false,
	} {
		if got := names.ValidAgent(name); got != want {
			t.Errorf("ValidAgent(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestValidSource(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]bool{
		"dev":                   true,
		"web-1":                 true,
		"a1":                    true,
		"a":                     true,
		"db_main":               true,
		strings.Repeat("a", 63): true,
		"-x":                    false,
		"_x":                    false,
		"../x":                  false,
		"x/y":                   false,
		"X":                     false,
		"a b":                   false,
		"$(id)":                 false,
		"evil\rline":            false,
		"":                      false,
		strings.Repeat("a", 64): false,
	} {
		if got := names.ValidSource(name); got != want {
			t.Errorf("ValidSource(%q) = %v, want %v", name, got, want)
		}
	}
}
