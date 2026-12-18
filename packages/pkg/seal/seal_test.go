package seal_test

import (
	"path/filepath"
	"testing"

	"filippo.io/age"

	"backuperrr/pkg/seal"
)

func TestSealOpenRoundTrip(t *testing.T) {
	t.Parallel()

	agent, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	other, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	want := seal.AgentCredentials{Version: 2, Agent: "dev", Repository: "rest:http://x/dev/", Password: "pw"}
	armored, err := seal.Seal(want, agent.Recipient().String())
	if err != nil {
		t.Fatal(err)
	}

	var got seal.AgentCredentials
	if err = seal.Open(armored, &got, agent); err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if got != want {
		t.Errorf("Open() = %+v, want %+v", got, want)
	}
	if err = seal.Open(armored, &got, other); err == nil {
		t.Error("Open() with the wrong identity succeeded")
	}
}

func TestLoadOrCreateIsStable(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "state", "identity.age")
	first, created, err := seal.LoadOrCreateHybrid(path)
	if err != nil || !created {
		t.Fatalf("first LoadOrCreateHybrid() = %v, %v", created, err)
	}
	second, created, err := seal.LoadOrCreateHybrid(path)
	if err != nil || created {
		t.Fatalf("second LoadOrCreateHybrid() = %v, %v", created, err)
	}
	if first.Recipient().String() != second.Recipient().String() {
		t.Error("identity changed between loads")
	}
	if seal.Fingerprint(first.Recipient().String()) != seal.Fingerprint(" "+second.Recipient().String()+"\n") {
		t.Error("fingerprint is not stable under whitespace")
	}
}
