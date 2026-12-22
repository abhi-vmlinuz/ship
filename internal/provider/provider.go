package provider

import (
	"context"
	"fmt"
)

// Release is the metadata for one release.
type Release struct {
	Owner      string
	Repo       string
	Tag        string
	Title      string
	Notes      string
	Draft      bool
	Prerelease bool
}

// Provider publishes releases to a forge.
type Provider interface {
	Name() string
	AuthStatus(ctx context.Context) error
	ReleaseExists(ctx context.Context, owner, repo, tag string) (bool, error)
	CreateRelease(ctx context.Context, r Release) error
	EditRelease(ctx context.Context, owner, repo, tag, notes string) error
	UploadAsset(ctx context.Context, owner, repo, tag, path string) error
	ListAssets(ctx context.Context, owner, repo, tag string) ([]string, error)
	DownloadAsset(ctx context.Context, owner, repo, tag, name, destDir string) error
}

var registry = map[string]func() Provider{}

func Register(name string, f func() Provider) { registry[name] = f }

func New(name string) (Provider, error) {
	f, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("unknown provider %q", name)
	}
	return f(), nil
}
