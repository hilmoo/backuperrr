package token_test

import (
	"testing"

	"backuperrr/pkg/token"
)

func TestGenerateIsUniqueAndHashIsStable(t *testing.T) {
	t.Parallel()

	a, err := token.Generate()
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	b, err := token.Generate()
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if a == b {
		t.Fatal("Generate() returned the same token twice")
	}
	hashA := token.Hash(a)
	if hashA != token.Hash(a) {
		t.Error("Hash() is not deterministic")
	}
	if hashA == token.Hash(b) {
		t.Error("Hash() maps two tokens to the same hash")
	}
}
