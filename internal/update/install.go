package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/sign"
)

// InstallResult describes one install or rollback operation.
type InstallResult struct {
	Updated bool
	From    string
	To      string
	Path    string
	Backup  string
	Message string
}

// ManagedError explains why a package-managed installation was not replaced.
type ManagedError struct {
	Manager string
	Path    string
}

func (e *ManagedError) Error() string {
	base := filepath.Base(e.Path)
	switch e.Manager {
	case "dpkg":
		return fmt.Sprintf("%s is managed by dpkg; upgrade with: sudo apt update && sudo apt install --only-upgrade %s", e.Path, base)
	case "rpm":
		return fmt.Sprintf("%s is managed by rpm; upgrade with: sudo dnf upgrade %s", e.Path, base)
	case "xbps":
		return fmt.Sprintf("%s is managed by xbps; upgrade with: sudo xbps-install -Su", e.Path)
	case "pacman":
		return fmt.Sprintf("%s is managed by pacman; upgrade with: sudo pacman -Syu %s", e.Path, base)
	default:
		return fmt.Sprintf("%s is managed by %s; upgrade through the system package manager", e.Path, e.Manager)
	}
}

// DetectManaged reports which package manager owns path, if any.
func DetectManaged(path string) string {
	checks := []struct {
		manager string
		bin     string
		args    []string
	}{
		{"dpkg", "dpkg", []string{"-S", path}},
		{"rpm", "rpm", []string{"-qf", path}},
		{"xbps", "xbps-query", []string{"-o", path}},
		{"pacman", "pacman", []string{"-Qo", path}},
	}
	for _, check := range checks {
		if _, err := exec.LookPath(check.bin); err != nil {
			continue
		}
		if err := exec.Command(check.bin, check.args...).Run(); err == nil {
			return check.manager
		}
	}
	return ""
}

func (c *Client) executablePath() (string, error) {
	path := c.Executable
	if path == "" {
		var err error
		path, err = os.Executable()
		if err != nil {
			return "", err
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return abs, nil
}

func (c *Client) managedBy(path string) string {
	if c.DetectManaged != nil {
		return c.DetectManaged(path)
	}
	return DetectManaged(path)
}

func (c *Client) binaryName() string {
	name := c.Binary
	if name == "" {
		name = filepath.Base(c.Executable)
	}
	name = filepath.Base(name)
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "app"
	}
	return name
}

func (c *Client) assetFileName(version string) string {
	name := c.binaryName()
	if c.assetMode() == "flat" {
		return fmt.Sprintf("%s-%s-%s", name, c.osName(), c.archName())
	}
	return fmt.Sprintf("%s_%s_%s_%s.tar.gz", name, version, c.osName(), c.archName())
}

func (c *Client) acquireLock() (func(), error) {
	lockPath := c.LockPath
	if lockPath == "" {
		lockPath = filepath.Join(config.StateDir(), "update.lock")
	}
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("another update is in progress (%s); remove it if no updater is running", lockPath)
		}
		return nil, err
	}
	fmt.Fprintf(f, "%d\n", os.Getpid())
	f.Close()
	return func() { os.Remove(lockPath) }, nil
}

func (c *Client) downloadAsset(ctx context.Context, rel githubRelease, name, dest string) error {
	var assetURL string
	for _, a := range rel.Assets {
		if a.Name == name {
			assetURL = a.URL
			break
		}
	}
	if assetURL == "" {
		return fmt.Errorf("release %s has no asset %s", rel.TagName, name)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/octet-stream")
	req.Header.Set("User-Agent", "ship-updater")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("download %s: %s: %s", name, resp.Status, strings.TrimSpace(string(body)))
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	const maxAssetSize = 512 << 20
	written, copyErr := io.Copy(f, io.LimitReader(resp.Body, maxAssetSize+1))
	closeErr := f.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if written > maxAssetSize {
		return fmt.Errorf("download %s: asset exceeds %d bytes", name, maxAssetSize)
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func checksumFor(checksumsPath, assetName string) (string, error) {
	b, err := os.ReadFile(checksumsPath)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		if fields[1] == assetName {
			sum := strings.ToLower(fields[0])
			if len(sum) != 64 {
				return "", fmt.Errorf("checksums.txt: malformed sha256 for %s", assetName)
			}
			return sum, nil
		}
	}
	return "", fmt.Errorf("checksums.txt has no entry for %s", assetName)
}

func verifyChecksum(path, assetName, checksumsPath string) error {
	want, err := checksumFor(checksumsPath, assetName)
	if err != nil {
		return err
	}
	got, err := fileSHA256(path)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("%s: checksum mismatch", assetName)
	}
	return nil
}

func (c *Client) healthCheck(ctx context.Context, bin, expectVersion string) error {
	args := append([]string(nil), c.HealthCommand...)
	if len(args) == 0 {
		args = []string{"--version"}
	}
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(checkCtx, bin, args...).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return fmt.Errorf("staged binary health check failed: %v: %s", err, text)
	}
	if expectVersion != "" {
		want := strings.TrimPrefix(expectVersion, "v")
		if !strings.Contains(text, want) {
			return fmt.Errorf("staged binary health check reported %q, want version %s", text, want)
		}
	}
	return nil
}

func copyFileMode(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Chmod(mode); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func stageBeside(src, dest string) (string, error) {
	mode := os.FileMode(0o755)
	if info, err := os.Stat(dest); err == nil {
		mode = info.Mode().Perm()
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	f, err := os.CreateTemp(filepath.Dir(dest), "."+filepath.Base(dest)+".update-*")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	f.Close()
	os.Remove(tmp)
	if err := copyFileMode(src, tmp, mode|0o100); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return tmp, nil
}

func replaceWithBackup(tmp, dest, backup string, keepBackup bool) (string, error) {
	_, statErr := os.Stat(dest)
	exists := statErr == nil
	backedUp := false
	if exists && keepBackup {
		if err := os.Rename(dest, backup); err != nil {
			return "", fmt.Errorf("backup existing binary: %w", err)
		}
		backedUp = true
	}
	if err := os.Rename(tmp, dest); err != nil {
		if backedUp {
			_ = os.Rename(backup, dest)
		}
		return "", err
	}
	if dir, err := os.Open(filepath.Dir(dest)); err == nil {
		_ = dir.Sync()
		dir.Close()
	}
	if backedUp {
		return backup, nil
	}
	return "", nil
}

// Install verifies and atomically replaces the running binary with the newest
// release for the client's channel. Package-managed installations are refused
// unless the build policy explicitly allows replacement.
func (c *Client) Install(ctx context.Context) (InstallResult, error) {
	var res InstallResult
	if !c.Enabled {
		return res, fmt.Errorf("self-update is not enabled for %s", c.binaryName())
	}
	if strings.TrimSpace(c.PublicKey) == "" {
		return res, fmt.Errorf("update public key is not pinned in this build")
	}
	rel, err := c.resolveRelease(ctx)
	if err != nil {
		return res, err
	}
	res.From = strings.TrimPrefix(c.Current, "v")
	res.To = rel.TagName
	cmp, err := compareVersion(c.Current, rel.TagName)
	if err != nil {
		return res, err
	}
	if cmp <= 0 {
		res.Message = fmt.Sprintf("%s is already up to date (latest %s)", res.From, rel.TagName)
		return res, nil
	}
	dest, err := c.executablePath()
	if err != nil {
		return res, err
	}
	res.Path = dest
	if manager := c.managedBy(dest); manager != "" && !c.AllowPackageReplacement {
		return res, &ManagedError{Manager: manager, Path: dest}
	}
	assetName := c.assetFileName(strings.TrimPrefix(rel.TagName, "v"))
	if err := c.installVerified(ctx, rel, assetName, dest, &res); err != nil {
		return res, err
	}
	return res, nil
}

func (c *Client) installVerified(ctx context.Context, rel githubRelease, assetName, dest string, res *InstallResult) error {
	unlock, err := c.acquireLock()
	if err != nil {
		return err
	}
	defer unlock()

	tmpDir, err := os.MkdirTemp("", "ship-update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	checksums := filepath.Join(tmpDir, "checksums.txt")
	sig := filepath.Join(tmpDir, "checksums.txt.minisig")
	archive := filepath.Join(tmpDir, assetName)
	for _, item := range []struct{ name, dest string }{
		{"checksums.txt", checksums},
		{"checksums.txt.minisig", sig},
		{assetName, archive},
	} {
		if err := c.downloadAsset(ctx, rel, item.name, item.dest); err != nil {
			return err
		}
	}
	if err := sign.VerifyMinisignFile(checksums, sig, c.PublicKey); err != nil {
		return err
	}
	if err := verifyChecksum(archive, assetName, checksums); err != nil {
		return err
	}

	staged := archive
	if c.assetMode() != "flat" {
		extractDir := filepath.Join(tmpDir, "extract")
		if err := os.MkdirAll(extractDir, 0o755); err != nil {
			return err
		}
		staged, err = extractBinary(archive, extractDir, c.binaryName())
		if err != nil {
			return fmt.Errorf("extract %s: %w", assetName, err)
		}
	}
	if err := os.Chmod(staged, 0o755); err != nil {
		return err
	}
	if err := c.healthCheck(ctx, staged, rel.TagName); err != nil {
		return err
	}
	tmp, err := stageBeside(staged, dest)
	if err != nil {
		return err
	}
	backup, err := replaceWithBackup(tmp, dest, dest+".prev", c.KeepBackup)
	if err != nil {
		os.Remove(tmp)
		return err
	}
	res.Updated = true
	res.Backup = backup
	res.Message = fmt.Sprintf("updated %s from %s to %s", dest, res.From, rel.TagName)
	return nil
}

// Rollback restores the binary saved by the most recent update.
func (c *Client) Rollback(ctx context.Context) (InstallResult, error) {
	var res InstallResult
	dest, err := c.executablePath()
	if err != nil {
		return res, err
	}
	res.Path = dest
	backup := dest + ".prev"
	if _, err := os.Stat(backup); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return res, fmt.Errorf("no previous binary to roll back to (%s)", backup)
		}
		return res, err
	}
	if manager := c.managedBy(dest); manager != "" && !c.AllowPackageReplacement {
		return res, &ManagedError{Manager: manager, Path: dest}
	}
	if err := c.healthCheck(ctx, backup, ""); err != nil {
		return res, fmt.Errorf("previous binary failed health check: %w", err)
	}
	unlock, err := c.acquireLock()
	if err != nil {
		return res, err
	}
	defer unlock()
	tmp, err := stageBeside(backup, dest)
	if err != nil {
		return res, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		os.Remove(tmp)
		return res, err
	}
	if dir, err := os.Open(filepath.Dir(dest)); err == nil {
		_ = dir.Sync()
		dir.Close()
	}
	_ = os.Remove(backup)
	res.Updated = true
	res.Message = fmt.Sprintf("rolled back %s from %s", dest, backup)
	return res, nil
}
