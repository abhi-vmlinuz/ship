package sign

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	testMinisignPub = "RWSfUDYXItakmrwrk70dj0/vFBkzwKtaMFDa37nh4tzMJBeRkQAMxKM8"
	testMinisignSig = `untrusted comment: signature from minisign secret key
RUSfUDYXItakmpX3JFJeZQzYPSyyy4uIyKJ377vCQ/Nz1UfXCiJsLv9eIgR2Iz+aHK0SyRP0mw9ylnLrfgjmJTHcIvvVg3VQHA8=
trusted comment: timestamp:1797857669	file:payload.txt	hashed
BwXYlQYQ52OG1S1fBepLdmxfI5wSBSAnCEB4bIoFK5pII9Dr0qRqwqxaevSNcs3QfIOa6hIPmWai8uZ6BnnhAw==
`
	testMinisignPayload = "ship checksum payload 0123456789\n"
)

func writeMinisignFixture(t *testing.T, payload string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	msg := filepath.Join(dir, "payload.txt")
	sig := msg + ".minisig"
	if err := os.WriteFile(msg, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sig, []byte(testMinisignSig), 0o644); err != nil {
		t.Fatal(err)
	}
	return msg, sig
}

func TestVerifyMinisignFileNative(t *testing.T) {
	msg, sig := writeMinisignFixture(t, testMinisignPayload)
	if err := VerifyMinisignFile(msg, sig, testMinisignPub); err != nil {
		t.Fatalf("valid minisign signature rejected: %v", err)
	}
}

func TestVerifyMinisignFileRejectsTampering(t *testing.T) {
	msg, sig := writeMinisignFixture(t, testMinisignPayload+"tampered")
	if err := VerifyMinisignFile(msg, sig, testMinisignPub); err == nil || !strings.Contains(err.Error(), "verification failed") {
		t.Fatalf("tampered message error = %v", err)
	}

	msg, sig = writeMinisignFixture(t, testMinisignPayload)
	b, _ := os.ReadFile(sig)
	tamperedSig := strings.Replace(string(b), "timestamp:1797857669", "timestamp:1797857670", 1)
	os.WriteFile(sig, []byte(tamperedSig), 0o644)
	if err := VerifyMinisignFile(msg, sig, testMinisignPub); err == nil || !strings.Contains(err.Error(), "trusted comment") {
		t.Fatalf("tampered trusted comment error = %v", err)
	}

	msg, sig = writeMinisignFixture(t, testMinisignPayload)
	if err := VerifyMinisignFile(msg, sig, "RWTD4xpBLmOYKlpBZmp4jFfJ8hpg3p5v3bOlzl9bFpFDoJEN7D4nuPTG"); err == nil || !strings.Contains(err.Error(), "key id") {
		t.Fatalf("wrong key error = %v", err)
	}
}

func TestVerifyMinisignFileRejectsLegacyAlgorithmFromBadInput(t *testing.T) {
	msg, sig := writeMinisignFixture(t, testMinisignPayload)
	if err := VerifyMinisignFile(msg, sig, "not-base64"); err == nil {
		t.Fatal("expected error for malformed public key")
	}
}
