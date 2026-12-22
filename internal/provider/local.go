package provider

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
)

func init() { Register("local", func() Provider { return localProvider{} }) }

// localProvider writes release assets to a directory (default ./dist).
type localProvider struct{}

func (localProvider) Name() string { return "local" }

func (localProvider) AuthStatus(context.Context) error { return nil }

func (l localProvider) dir() string {
	if d := os.Getenv("SHIP_LOCAL_DIR"); d != "" {
		return d
	}
	return "dist"
}

func (l localProvider) releaseDir(tag string) string { return filepath.Join(l.dir(), tag) }

func (l localProvider) ReleaseExists(_ context.Context, _, _, tag string) (bool, error) {
	_, err := os.Stat(l.releaseDir(tag))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func (l localProvider) CreateRelease(_ context.Context, r Release) error {
	return os.MkdirAll(l.releaseDir(r.Tag), 0o755)
}

func (l localProvider) EditRelease(_ context.Context, _, _, tag, notes string) error {
	dir := filepath.Join(l.dir(), ".notes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, filepath.Base(tag)+".md"), []byte(notes), 0o644)
}

func (l localProvider) UploadAsset(_ context.Context, _, _, tag, path string) error {
	return copyFile(path, filepath.Join(l.releaseDir(tag), filepath.Base(path)))
}

func (l localProvider) ListAssets(_ context.Context, _, _, tag string) ([]string, error) {
	entries, err := os.ReadDir(l.releaseDir(tag))
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, nil
}

func (l localProvider) DownloadAsset(_ context.Context, _, _, tag, name, destDir string) error {
	return copyFile(filepath.Join(l.releaseDir(tag), name), filepath.Join(destDir, name))
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
