package seal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
	"filippo.io/age/armor"
)

const fingerprintHexLen = 16

var ErrNoRecipients = errors.New("seal: no recipients")

type AgentCredentials struct {
	Version int64  `json:"version"`
	Agent   string `json:"agent"`
	// Repository includes the gateway login.
	Repository string `json:"repository"`
	Password   string `json:"password"`
}

type RecoveryKit struct {
	Agent      string `json:"agent"`
	Repository string `json:"repository"`
	// GatewayRepository holds the agent's append-only gateway login. Kits sealed before it
	// existed leave it empty.
	GatewayRepository  string `json:"gateway_repository,omitempty"`
	CopyRepository     string `json:"copy_repository,omitempty"`
	RecoveryPassword   string `json:"recovery_password"`
	CredentialsVersion int64  `json:"credentials_version"`
}

func Fingerprint(publicKey string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(publicKey)))
	return hex.EncodeToString(sum[:])[:fingerprintHexLen]
}

// ParseRecipient accepts X25519 ("age1…") and hybrid ("age1pq1…") keys.
func ParseRecipient(publicKey string) (age.Recipient, error) {
	//nolint:staticcheck // operator keys from plain age-keygen are X25519; agents generate hybrid keys
	rs, err := age.ParseRecipients(strings.NewReader(strings.TrimSpace(publicKey)))
	if err != nil {
		return nil, fmt.Errorf("seal: %w", err)
	}
	if len(rs) != 1 {
		return nil, fmt.Errorf("seal: want one public key, got %d", len(rs))
	}
	return rs[0], nil
}

// Seal returns ASCII armor.
func Seal(v any, publicKeys ...string) (string, error) {
	if len(publicKeys) == 0 {
		return "", ErrNoRecipients
	}
	recipients := make([]age.Recipient, 0, len(publicKeys))
	for _, k := range publicKeys {
		r, err := ParseRecipient(k)
		if err != nil {
			return "", err
		}
		recipients = append(recipients, r)
	}
	plain, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("seal: encode: %w", err)
	}
	var out bytes.Buffer
	aw := armor.NewWriter(&out)
	w, err := age.Encrypt(aw, recipients...)
	if err != nil {
		return "", fmt.Errorf("seal: %w", err)
	}
	if _, err = w.Write(plain); err != nil {
		return "", fmt.Errorf("seal: %w", err)
	}
	if err = w.Close(); err != nil {
		return "", fmt.Errorf("seal: %w", err)
	}
	if err = aw.Close(); err != nil {
		return "", fmt.Errorf("seal: %w", err)
	}
	return out.String(), nil
}

func Open(armored string, v any, identities ...age.Identity) error {
	r, err := age.Decrypt(armor.NewReader(strings.NewReader(armored)), identities...)
	if err != nil {
		return fmt.Errorf("seal: %w", err)
	}
	plain, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("seal: %w", err)
	}
	if err = json.Unmarshal(plain, v); err != nil {
		return fmt.Errorf("seal: decode: %w", err)
	}
	return nil
}

func LoadIdentities(path string) ([]age.Identity, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("seal: %w", err)
	}
	defer f.Close()
	ids, err := age.ParseIdentities(f)
	if err != nil {
		return nil, fmt.Errorf("seal: %s: %w", path, err)
	}
	return ids, nil
}

// LoadOrCreateHybrid creates the file with mode 0600 when it does not exist.
func LoadOrCreateHybrid(path string) (*age.HybridIdentity, bool, error) {
	b, err := os.ReadFile(path)
	if err == nil {
		id, parseErr := parseHybrid(b)
		return id, false, parseErr
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, false, fmt.Errorf("seal: %w", err)
	}
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		return nil, false, fmt.Errorf("seal: %w", err)
	}
	content := fmt.Sprintf("# public key: %s\n%s\n", id.Recipient(), id)
	if err = writeFileAtomic(path, []byte(content)); err != nil {
		return nil, false, err
	}
	return id, true, nil
}

func parseHybrid(b []byte) (*age.HybridIdentity, error) {
	for line := range strings.Lines(string(b)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		id, err := age.ParseHybridIdentity(line)
		if err != nil {
			return nil, fmt.Errorf("seal: identity: %w", err)
		}
		return id, nil
	}
	return nil, errors.New("seal: identity file has no key")
}

func writeFileAtomic(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("seal: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, content, 0o600); err != nil {
		return fmt.Errorf("seal: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("seal: %w", err)
	}
	return nil
}

// LoadIdentity fails unless the file holds exactly one X25519 or hybrid key.
func LoadIdentity(path string) (age.Identity, string, error) {
	ids, err := LoadIdentities(path)
	if err != nil {
		return nil, "", err
	}
	if len(ids) != 1 {
		return nil, "", fmt.Errorf("seal: %s: want one key, got %d", path, len(ids))
	}
	switch id := ids[0].(type) {
	case *age.HybridIdentity:
		return id, id.Recipient().String(), nil
	case *age.X25519Identity:
		return id, id.Recipient().String(), nil
	default:
		return nil, "", fmt.Errorf("seal: %s: unsupported key type %T", path, id)
	}
}
