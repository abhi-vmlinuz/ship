package sign

import (
	"context"
	"fmt"
	"os/exec"
)

// Signer shells out to minisign. Passphrase handling is minisign's own:
// a passphrase-less key is required for unattended runs.
type Signer struct {
	Key       string
	PublicKey string
}

func (s Signer) Sign(ctx context.Context, file string) error {
	out, err := exec.CommandContext(ctx, "minisign", "-S", "-s", s.Key, "-m", file, "-x", file+".minisig").CombinedOutput()
	if err != nil {
		return fmt.Errorf("minisign sign: %v: %s", err, out)
	}
	return nil
}

func (s Signer) Verify(ctx context.Context, file string) error {
	out, err := exec.CommandContext(ctx, "minisign", "-V", "-P", s.PublicKey, "-m", file, "-x", file+".minisig").CombinedOutput()
	if err != nil {
		return fmt.Errorf("minisign verify: %v: %s", err, out)
	}
	return nil
}
