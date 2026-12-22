// Package onboard implements ship's one-time machine setup: create a
// passphrase-less Ed25519 minisign key pair and write the global config that
// points at it. CLI, TUI and MCP all call the same Run/Inspect functions so
// onboarding can only happen once, from whichever surface gets there first.
package onboard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/sign"
)

const (
	DefaultKeyName = "minisign.key"
	DefaultPubName = "minisign.pub"
)

// State describes whether machine onboarding has already happened.
type State struct {
	Done          bool   `json:"done"`
	ConfigPath    string `json:"config_path"`
	KeyPath       string `json:"key_path"`
	PublicKeyPath string `json:"public_key_path"`
	PublicKey     string `json:"public_key,omitempty"`
	Detail        string `json:"detail,omitempty"`
}

// Result is returned by Run.
type Result struct {
	Created bool   `json:"created"`
	State   State  `json:"state"`
	Message string `json:"message"`
}

// Inspect reports the current onboarding state without changing anything.
func Inspect() (State, error) {
	g, err := config.LoadGlobal()
	if err != nil {
		return State{}, err
	}
	st := State{
		ConfigPath:    filepath.Join(config.ConfigDir(), "config.toml"),
		KeyPath:       g.Sign.Key,
		PublicKeyPath: filepath.Join(config.ConfigDir(), DefaultPubName),
		PublicKey:     g.Sign.PublicKey,
	}
	if st.KeyPath == "" {
		st.KeyPath = filepath.Join(config.ConfigDir(), DefaultKeyName)
	} else {
		st.PublicKeyPath = filepath.Join(filepath.Dir(st.KeyPath), DefaultPubName)
	}
	if g.Sign.Key != "" && g.Sign.PublicKey != "" {
		st.Done = true
		st.Detail = "signing key already configured"
		return st, nil
	}
	if g.Sign.Key != "" || g.Sign.PublicKey != "" {
		st.Detail = "incomplete signing config: set both [sign].key and [sign].public_key, or remove them"
		return st, nil
	}
	if fileExists(st.KeyPath) || fileExists(st.PublicKeyPath) {
		st.Detail = "key files already exist; configure [sign] manually or remove them first"
		return st, nil
	}
	st.Detail = "no signing key configured"
	return st, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func lock() (func(), error) {
	dir := config.ConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(dir, "onboard.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("another ship onboarding is already in progress (%s)", lockPath)
		}
		return nil, err
	}
	fmt.Fprintf(f, "%d\n", os.Getpid())
	f.Close()
	return func() { _ = os.Remove(lockPath) }, nil
}

// Run performs onboarding once. If the machine is already onboarded it
// returns Created=false and changes nothing. It never overwrites an existing
// key file or partially configured [sign] values.
func Run(ctx context.Context) (Result, error) {
	var res Result
	st, err := Inspect()
	if err != nil {
		return res, err
	}
	if st.Done {
		res.State = st
		res.Message = "already onboarded: " + st.ConfigPath + " (no changes)"
		return res, nil
	}
	unlock, err := lock()
	if err != nil {
		return res, err
	}
	defer unlock()

	// Re-check under the lock so concurrent TUI and CLI runs cannot both create a key.
	st, err = Inspect()
	if err != nil {
		return res, err
	}
	if st.Done {
		res.State = st
		res.Message = "already onboarded: " + st.ConfigPath + " (no changes)"
		return res, nil
	}
	g, err := config.LoadGlobal()
	if err != nil {
		return res, err
	}
	if g.Sign.Key != "" || g.Sign.PublicKey != "" {
		return res, fmt.Errorf("incomplete signing configuration: set both [sign].key and [sign].public_key, or remove them before onboarding")
	}
	for _, path := range []string{st.KeyPath, st.PublicKeyPath} {
		if fileExists(path) {
			return res, fmt.Errorf("refusing to overwrite existing key file %s; configure [sign] manually or remove it first", path)
		}
	}
	if _, err := exec.LookPath("minisign"); err != nil {
		return res, fmt.Errorf("minisign is required on PATH to generate the signing key")
	}

	if err := generate(ctx, st.KeyPath, st.PublicKeyPath); err != nil {
		_ = os.Remove(st.KeyPath)
		_ = os.Remove(st.PublicKeyPath)
		return res, err
	}
	if err := os.Chmod(st.KeyPath, 0o600); err != nil {
		_ = os.Remove(st.KeyPath)
		_ = os.Remove(st.PublicKeyPath)
		return res, err
	}
	_ = os.Chmod(st.PublicKeyPath, 0o644)

	publicKey, err := readPublicKey(st.PublicKeyPath)
	if err != nil {
		_ = os.Remove(st.KeyPath)
		_ = os.Remove(st.PublicKeyPath)
		return res, err
	}
	if err := sign.ValidateMinisignPublicKey(publicKey); err != nil {
		_ = os.Remove(st.KeyPath)
		_ = os.Remove(st.PublicKeyPath)
		return res, fmt.Errorf("generated public key is not usable by ship: %w", err)
	}
	g.Sign.Key = st.KeyPath
	g.Sign.PublicKey = publicKey
	if err := config.SaveGlobal(g); err != nil {
		_ = os.Remove(st.KeyPath)
		_ = os.Remove(st.PublicKeyPath)
		return res, err
	}
	st.Done = true
	st.PublicKey = publicKey
	st.Detail = "onboarding complete"
	res = Result{
		Created: true,
		State:   st,
		Message: fmt.Sprintf("onboarded ship: created %s and %s; wrote %s", st.KeyPath, st.PublicKeyPath, st.ConfigPath),
	}
	return res, nil
}

// generate prefers an explicit Ed25519 key (-E) so the pinned-key updater can
// verify it natively. Older minisign releases without -E only generate Ed25519.
func generate(ctx context.Context, keyPath, pubPath string) error {
	out, err := exec.CommandContext(ctx, "minisign", "-G", "-E", "-W", "-p", pubPath, "-s", keyPath).CombinedOutput()
	if err == nil {
		return nil
	}
	text := strings.ToLower(string(out))
	if !strings.Contains(text, "-e") && !strings.Contains(text, "invalid option") && !strings.Contains(text, "unknown option") && !strings.Contains(text, "usage:") {
		return fmt.Errorf("minisign key generation failed: %v: %s", err, strings.TrimSpace(string(out)))
	}
	_ = os.Remove(keyPath)
	_ = os.Remove(pubPath)
	out2, err2 := exec.CommandContext(ctx, "minisign", "-G", "-W", "-p", pubPath, "-s", keyPath).CombinedOutput()
	if err2 != nil {
		return fmt.Errorf("minisign key generation failed: %v: %s", err2, strings.TrimSpace(string(out2)))
	}
	return nil
}

func readPublicKey(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "untrusted comment:") || strings.HasPrefix(line, "trusted comment:") {
			continue
		}
		return line, nil
	}
	return "", fmt.Errorf("no public key found in %s", path)
}
