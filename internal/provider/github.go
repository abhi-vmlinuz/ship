package provider

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func init() { Register("github", func() Provider { return githubProvider{} }) }

type githubProvider struct{}

func (githubProvider) Name() string { return "github" }

func gh(ctx context.Context, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.String(), err
}

func repoArg(owner, repo string) string { return owner + "/" + repo }

func (githubProvider) AuthStatus(ctx context.Context) error {
	if _, err := gh(ctx, "", "auth", "status"); err != nil {
		return fmt.Errorf("gh auth: %w", err)
	}
	return nil
}

func (githubProvider) ReleaseExists(ctx context.Context, owner, repo, tag string) (bool, error) {
	_, err := gh(ctx, "", "release", "view", tag, "--repo", repoArg(owner, repo))
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return false, err
}

func (githubProvider) CreateRelease(ctx context.Context, r Release) error {
	args := []string{"release", "create", r.Tag, "--repo", repoArg(r.Owner, r.Repo), "--title", r.Title, "--notes-file", "-"}
	if r.Draft {
		args = append(args, "--draft")
	}
	if r.Prerelease {
		args = append(args, "--prerelease")
	}
	if _, err := gh(ctx, r.Notes, args...); err != nil {
		return fmt.Errorf("gh release create: %w", err)
	}
	return nil
}

func (githubProvider) EditRelease(ctx context.Context, owner, repo, tag, notes string) error {
	if _, err := gh(ctx, notes, "release", "edit", tag, "--repo", repoArg(owner, repo), "--notes-file", "-"); err != nil {
		return fmt.Errorf("gh release edit: %w", err)
	}
	return nil
}

func (githubProvider) UploadAsset(ctx context.Context, owner, repo, tag, path string) error {
	if _, err := gh(ctx, "", "release", "upload", tag, path, "--repo", repoArg(owner, repo), "--clobber"); err != nil {
		return fmt.Errorf("gh release upload: %w", err)
	}
	return nil
}

func (githubProvider) ListAssets(ctx context.Context, owner, repo, tag string) ([]string, error) {
	out, err := gh(ctx, "", "release", "view", tag, "--repo", repoArg(owner, repo), "--json", "assets", "-q", ".assets[].name")
	if err != nil {
		return nil, fmt.Errorf("gh release view: %w", err)
	}
	return strings.Fields(out), nil
}

func (githubProvider) DownloadAsset(ctx context.Context, owner, repo, tag, name, destDir string) error {
	if _, err := gh(ctx, "", "release", "download", tag, "--repo", repoArg(owner, repo), "--pattern", name, "--dir", destDir); err != nil {
		return fmt.Errorf("gh release download: %w", err)
	}
	return nil
}
