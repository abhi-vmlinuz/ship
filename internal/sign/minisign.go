package sign

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/crypto/blake2b"
)

// Minisign key algorithms. minisign public keys use "Ed"; signatures are
// either prehashed ("ED", BLAKE2b-512) or legacy pure Ed25519 ("Ed").
var (
	minisignKeyAlg    = [2]byte{'E', 'd'}
	minisignHashAlg   = [2]byte{'E', 'D'}
	minisignLegacyAlg = [2]byte{'E', 'd'}
)

// ValidateMinisignPublicKey checks that encoded is a supported Ed25519
// minisign public key string.
func ValidateMinisignPublicKey(encoded string) error {
	_, _, err := parseMinisignPublicKey(encoded)
	return err
}

// VerifyMinisignFile verifies file against a minisign signature without
// shelling out to the minisign binary. publicKey is the base64 public key
// string printed by minisign -G / stored in ship config. Both the signature
// over the file and the signature over the trusted comment are checked.
func VerifyMinisignFile(file, sigFile, publicKey string) error {
	keyID, pub, err := parseMinisignPublicKey(publicKey)
	if err != nil {
		return err
	}
	sig, err := readMinisignSignature(sigFile)
	if err != nil {
		return err
	}
	if sig.keyID != keyID {
		return fmt.Errorf("minisign: signature key id does not match public key")
	}

	if err := verifyMinisignMessage(file, sig, pub); err != nil {
		return err
	}
	globalMsg := make([]byte, 0, len(sig.signature)+len(sig.trustedComment))
	globalMsg = append(globalMsg, sig.signature...)
	globalMsg = append(globalMsg, []byte(sig.trustedComment)...)
	if !ed25519.Verify(pub, globalMsg, sig.global) {
		return fmt.Errorf("minisign: trusted comment signature verification failed")
	}
	return nil
}

type minisignSignature struct {
	prehashed      bool
	keyID          [8]byte
	signature      []byte
	trustedComment string
	global         []byte
}

func parseMinisignPublicKey(encoded string) ([8]byte, ed25519.PublicKey, error) {
	var keyID [8]byte
	encoded = strings.TrimSpace(encoded)
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return keyID, nil, fmt.Errorf("minisign: public key is not valid base64: %w", err)
	}
	// 2 algorithm bytes, 8 key id bytes, 32 Ed25519 public key bytes.
	if len(raw) != 42 {
		return keyID, nil, fmt.Errorf("minisign: public key has %d bytes, want 42", len(raw))
	}
	if [2]byte{raw[0], raw[1]} != minisignKeyAlg {
		return keyID, nil, fmt.Errorf("minisign: unsupported public key algorithm")
	}
	copy(keyID[:], raw[2:10])
	pub := ed25519.PublicKey(append([]byte(nil), raw[10:42]...))
	return keyID, pub, nil
}

func readMinisignSignature(path string) (minisignSignature, error) {
	var sig minisignSignature
	b, err := os.ReadFile(path)
	if err != nil {
		return sig, err
	}
	// Keep the trusted comment bytes intact aside from line endings.
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) < 4 {
		return sig, fmt.Errorf("minisign: signature file is truncated")
	}
	if !strings.HasPrefix(lines[0], "untrusted comment: ") {
		return sig, fmt.Errorf("minisign: missing untrusted comment line")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(lines[1]))
	if err != nil {
		return sig, fmt.Errorf("minisign: signature is not valid base64: %w", err)
	}
	if len(raw) != 74 {
		return sig, fmt.Errorf("minisign: signature has %d bytes, want 74", len(raw))
	}
	alg := [2]byte{raw[0], raw[1]}
	switch alg {
	case minisignHashAlg:
		sig.prehashed = true
	case minisignLegacyAlg:
		sig.prehashed = false
	default:
		return sig, fmt.Errorf("minisign: unsupported signature algorithm")
	}
	copy(sig.keyID[:], raw[2:10])
	sig.signature = append([]byte(nil), raw[10:74]...)

	const trustedPrefix = "trusted comment: "
	if !strings.HasPrefix(lines[2], trustedPrefix) {
		return sig, fmt.Errorf("minisign: missing trusted comment line")
	}
	sig.trustedComment = strings.TrimSuffix(lines[2][len(trustedPrefix):], "\r")
	if len(sig.trustedComment) == 0 {
		return sig, errors.New("minisign: empty trusted comment")
	}
	global, err := base64.StdEncoding.DecodeString(strings.TrimSpace(lines[3]))
	if err != nil {
		return sig, fmt.Errorf("minisign: global signature is not valid base64: %w", err)
	}
	if len(global) != ed25519.SignatureSize {
		return sig, fmt.Errorf("minisign: global signature has %d bytes, want %d", len(global), ed25519.SignatureSize)
	}
	sig.global = global
	return sig, nil
}

func verifyMinisignMessage(file string, sig minisignSignature, pub ed25519.PublicKey) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	if !sig.prehashed {
		data, err := io.ReadAll(f)
		if err != nil {
			return err
		}
		if !ed25519.Verify(pub, data, sig.signature) {
			return fmt.Errorf("minisign: signature verification failed")
		}
		return nil
	}
	h, err := blake2b.New512(nil)
	if err != nil {
		return err
	}
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if !ed25519.Verify(pub, h.Sum(nil), sig.signature) {
		return fmt.Errorf("minisign: signature verification failed")
	}
	return nil
}
