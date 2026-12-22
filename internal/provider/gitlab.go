package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"path"
	"strings"
)

func init() { Register("gitlab", func() Provider { return gitlabProvider{} }) }

type gitlabProvider struct{}

func (gitlabProvider) Name() string { return "gitlab" }

// glab keeps stdout separate from stderr so JSON output is not polluted by
// glab's update notices; on failure both streams are included in the error.
func glab(ctx context.Context, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "glab", args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(stdout.String() + "\n" + stderr.String())
		if text != "" {
			return text, fmt.Errorf("%w: %s", err, text)
		}
		return text, err
	}
	return stdout.String(), nil
}

func (gitlabProvider) AuthStatus(ctx context.Context) error {
	if _, err := glab(ctx, "", "auth", "status"); err != nil {
		return fmt.Errorf("glab auth: %w", err)
	}
	return nil
}

func (gitlabProvider) ReleaseExists(ctx context.Context, owner, repo, tag string) (bool, error) {
	_, err := glab(ctx, "", "release", "view", tag, "--repo", repoArg(owner, repo))
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return false, err
}

func (gitlabProvider) CreateRelease(ctx context.Context, r Release) error {
	// glab's release create updates an existing release too; --no-update is
	// deliberately not passed so CreateRelease stays a no-op on retries.
	if _, err := glab(ctx, r.Notes, "release", "create", r.Tag, "--repo", repoArg(r.Owner, r.Repo), "--name", r.Title, "--notes-file", "-"); err != nil {
		return fmt.Errorf("glab release create: %w", err)
	}
	return nil
}

func (gitlabProvider) EditRelease(ctx context.Context, owner, repo, tag, notes string) error {
	// glab has no `release edit`; `release create` updates the existing release
	// fields that are supplied.
	if _, err := glab(ctx, notes, "release", "create", tag, "--repo", repoArg(owner, repo), "--notes-file", "-"); err != nil {
		return fmt.Errorf("glab release update: %w", err)
	}
	return nil
}

func (gitlabProvider) UploadAsset(ctx context.Context, owner, repo, tag, file string) error {
	if _, err := glab(ctx, "", "release", "upload", tag, file, "--repo", repoArg(owner, repo)); err != nil {
		return fmt.Errorf("glab release upload: %w", err)
	}
	return nil
}

type glabRelease struct {
	Assets struct {
		Links []struct {
			Name           string `json:"name"`
			URL            string `json:"url"`
			DirectAssetURL string `json:"direct_asset_url"`
		} `json:"links"`
	} `json:"assets"`
}

func (gitlabProvider) ListAssets(ctx context.Context, owner, repo, tag string) ([]string, error) {
	out, err := glab(ctx, "", "release", "view", tag, "--repo", repoArg(owner, repo), "--output", "json")
	if err != nil {
		return nil, fmt.Errorf("glab release view: %w", err)
	}
	var rel glabRelease
	if err := json.Unmarshal([]byte(out), &rel); err != nil {
		return nil, fmt.Errorf("glab release view: decode assets: %w", err)
	}
	var names []string
	for _, link := range rel.Assets.Links {
		name := strings.TrimSpace(link.Name)
		if name == "" {
			raw := link.DirectAssetURL
			if raw == "" {
				raw = link.URL
			}
			if u, err := url.Parse(raw); err == nil && u.Path != "" {
				name = path.Base(u.Path)
			}
		}
		if name != "" {
			names = append(names, name)
		}
	}
	return names, nil
}

func (gitlabProvider) DownloadAsset(ctx context.Context, owner, repo, tag, name, destDir string) error {
	if _, err := glab(ctx, "", "release", "download", tag, "--repo", repoArg(owner, repo), "--asset-name", name, "--dir", destDir); err != nil {
		return fmt.Errorf("glab release download: %w", err)
	}
	return nil
}
