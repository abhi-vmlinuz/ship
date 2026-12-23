// Package update implements ship's self-update policy: signed release lookup,
// channel and interval preferences, a local check cache, and safe binary
// replacement with package-manager protection, health checks and rollback.
package update

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

// Embedded ship update metadata. Release builds inject these from ship.toml's
// [update] section via -ldflags, and the public key is a non-secret trust
// anchor pinned in the binary rather than read from mutable local config.
var (
	RepoOwner            = "abhi-vmlinuz"
	RepoName             = "ship"
	DefaultPublicKey     = "RWTD4xpBLmOYKlpBZmp4jFfJ8hpg3p5v3bOlzl9bFpFDoJEN7D4nuPTG"
	DefaultBinary        = "ship"
	DefaultAsset         = "archive"
	DefaultHealthCommand = "--version"
)

// Policy is the app-author-controlled part of the update contract. It is
// committed in ship.toml and compiled into the app; users cannot weaken it.
type Policy struct {
	Enabled                 bool
	Owner                   string
	Repo                    string
	Binary                  string
	Asset                   string
	PublicKey               string
	Channel                 string
	HealthCommand           []string
	AllowPackageReplacement bool
	KeepBackup              bool
}

// ShipPolicy returns the policy compiled into the ship binary itself.
func ShipPolicy() Policy {
	health := strings.Fields(DefaultHealthCommand)
	if len(health) == 0 {
		health = []string{"--version"}
	}
	return Policy{
		Enabled:       true,
		Owner:         RepoOwner,
		Repo:          RepoName,
		Binary:        DefaultBinary,
		Asset:         DefaultAsset,
		PublicKey:     DefaultPublicKey,
		Channel:       "stable",
		HealthCommand: health,
		KeepBackup:    true,
	}
}

// PolicyFromProject resolves a repository's committed update policy,
// defaulting source identity and installation rules when omitted.
func PolicyFromProject(p config.Project) Policy {
	pol := Policy{
		Enabled:                 p.Update.Enabled,
		Owner:                   p.Update.Owner,
		Repo:                    p.Update.Repo,
		Binary:                  p.Update.Binary,
		Asset:                   p.Update.Asset,
		PublicKey:               p.Update.PublicKey,
		Channel:                 p.Update.Channel,
		HealthCommand:           append([]string(nil), p.Update.HealthCommand...),
		AllowPackageReplacement: p.Update.AllowPackageReplacement,
		KeepBackup:              p.Update.KeepBackup == nil || *p.Update.KeepBackup,
	}
	if pol.Owner == "" {
		pol.Owner = p.Owner
	}
	if pol.Repo == "" {
		pol.Repo = p.Repo
	}
	if pol.Binary == "" {
		pol.Binary = p.Name
	}
	if pol.Asset == "" {
		pol.Asset = "archive"
	}
	if pol.Channel == "" {
		pol.Channel = "stable"
	}
	if len(pol.HealthCommand) == 0 {
		pol.HealthCommand = []string{"--version"}
	}
	return pol
}

// NormalizeChannel validates the user-facing update channel.
func NormalizeChannel(channel string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case "", "stable":
		return "stable", nil
	case "beta":
		return "beta", nil
	default:
		return "", fmt.Errorf("unknown update channel %q (use stable or beta)", channel)
	}
}

// NormalizeInterval validates the automatic check cadence.
func NormalizeInterval(interval string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(interval)) {
	case "", "daily":
		return "daily", nil
	case "hourly":
		return "hourly", nil
	case "weekly":
		return "weekly", nil
	default:
		return "", fmt.Errorf("unknown update check interval %q (use hourly, daily or weekly)", interval)
	}
}

// IntervalDuration returns the automatic check cadence.
func IntervalDuration(interval string) time.Duration {
	switch strings.ToLower(strings.TrimSpace(interval)) {
	case "hourly":
		return time.Hour
	case "weekly":
		return 7 * 24 * time.Hour
	default:
		return 24 * time.Hour
	}
}

// Client talks to a release API and can install or roll back the running app.
// Its fields are injectable for tests.
type Client struct {
	BaseURL                 string
	HTTPClient              *http.Client
	Token                   string
	Owner                   string
	Repo                    string
	Binary                  string
	Asset                   string
	PublicKey               string
	Channel                 string
	Current                 string
	HealthCommand           []string
	Enabled                 bool
	AllowPackageReplacement bool
	KeepBackup              bool
	LockPath                string
	Executable              string
	OS                      string
	Arch                    string
	DetectManaged           func(string) string
	Now                     func() time.Time
}

// ClientFromPolicy builds a client from an app policy and running version.
func ClientFromPolicy(p Policy, current string) *Client {
	channel, err := NormalizeChannel(p.Channel)
	if err != nil {
		channel = "stable"
	}
	health := append([]string(nil), p.HealthCommand...)
	if len(health) == 0 {
		health = []string{"--version"}
	}
	return &Client{
		BaseURL:                 "https://api.github.com",
		HTTPClient:              &http.Client{Timeout: 30 * time.Second},
		Owner:                   p.Owner,
		Repo:                    p.Repo,
		Binary:                  p.Binary,
		Asset:                   p.Asset,
		PublicKey:               p.PublicKey,
		Channel:                 channel,
		Current:                 current,
		HealthCommand:           health,
		Enabled:                 p.Enabled,
		AllowPackageReplacement: p.AllowPackageReplacement,
		KeepBackup:              p.KeepBackup,
		Token:                   discoverGitHubToken(),
		Now:                     time.Now,
	}
}

// discoverGitHubToken finds an authenticated token without storing it. It checks
// the standard GitHub environment variables first, then asks the gh CLI for its
// active account token so public API checks use the authenticated rate limit.
func discoverGitHubToken() string {
	for _, key := range []string{"GITHUB_TOKEN", "GH_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	gh, err := exec.LookPath("gh")
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, gh, "auth", "token").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// ShipClient builds the client for ship itself using user preferences.
func ShipClient(g config.Global, current string) *Client {
	p := ShipPolicy()
	if channel, err := NormalizeChannel(g.Update.Channel); err == nil {
		p.Channel = channel
	}
	return ClientFromPolicy(p, current)
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (c *Client) apiBase() string {
	if strings.TrimSpace(c.BaseURL) != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return "https://api.github.com"
}

func (c *Client) osName() string {
	if c.OS != "" {
		return c.OS
	}
	return runtimeGOOS()
}

func (c *Client) archName() string {
	if c.Arch != "" {
		return c.Arch
	}
	return runtimeGOARCH()
}

func (c *Client) assetMode() string {
	switch strings.ToLower(strings.TrimSpace(c.Asset)) {
	case "flat":
		return "flat"
	default:
		return "archive"
	}
}
