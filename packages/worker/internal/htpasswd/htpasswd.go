package htpasswd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/crypto/bcrypt"

	"backuperrr/pkg/names"
)

// loginFileMode lets the gateway container, running as another user, read the file.
const loginFileMode = 0o644

var ErrInvalidUser = errors.New("htpasswd: user is not a valid agent name")

func Set(path, user, password string) error {
	if !names.ValidAgent(user) {
		return fmt.Errorf("%w: %q", ErrInvalidUser, user)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("htpasswd: %w", err)
	}
	return edit(path, user, user+":"+string(hash))
}

func Remove(path, user string) error {
	if !names.ValidAgent(user) {
		return fmt.Errorf("%w: %q", ErrInvalidUser, user)
	}
	return edit(path, user, "")
}

func Ensure(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDONLY, loginFileMode)
	if err != nil {
		return fmt.Errorf("htpasswd: %w", err)
	}
	return f.Close()
}

func edit(path, user, line string) error {
	unlock, err := lock(path + ".lock")
	if err != nil {
		return err
	}
	defer unlock()

	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("htpasswd: %w", err)
	}
	var out []string
	for l := range strings.Lines(string(b)) {
		l = strings.TrimRight(l, "\n")
		if l == "" || strings.HasPrefix(l, user+":") {
			continue
		}
		out = append(out, l)
	}
	if line != "" {
		out = append(out, line)
	}
	content := strings.Join(out, "\n")
	if content != "" {
		content += "\n"
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".htpasswd-*")
	if err != nil {
		return fmt.Errorf("htpasswd: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("htpasswd: %w", err)
	}
	if err = tmp.Chmod(loginFileMode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("htpasswd: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("htpasswd: %w", err)
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("htpasswd: %w", err)
	}
	return nil
}

func lock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("htpasswd: %w", err)
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("htpasswd: lock: %w", err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
