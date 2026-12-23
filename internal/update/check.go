package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/fileutil"
)

// CheckResult is the cached result of one release lookup.
type CheckResult struct {
	CheckedAt string `json:"checked_at"`
	Current   string `json:"current"`
	Latest    string `json:"latest,omitempty"`
	Channel   string `json:"channel"`
	Available bool   `json:"available"`
	Error     string `json:"error,omitempty"`
}

type releaseAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

type githubRelease struct {
	TagName    string         `json:"tag_name"`
	Prerelease bool           `json:"prerelease"`
	Draft      bool           `json:"draft"`
	Assets     []releaseAsset `json:"assets"`
}

func normalizeTag(tag string) (string, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return "", fmt.Errorf("release has no tag")
	}
	if semver.IsValid(tag) {
		return tag, nil
	}
	if !strings.HasPrefix(tag, "v") && semver.IsValid("v"+tag) {
		return "v" + tag, nil
	}
	return "", fmt.Errorf("release tag %q is not semver", tag)
}

func compareVersion(current, candidate string) (int, error) {
	cur, err := normalizeTag(current)
	if err != nil {
		return 0, fmt.Errorf("current version %q is not semver", current)
	}
	cand, err := normalizeTag(candidate)
	if err != nil {
		return 0, err
	}
	return semver.Compare(cand, cur), nil
}

func (c *Client) resolveRelease(ctx context.Context) (githubRelease, error) {
	var zero githubRelease
	if c.Owner == "" || c.Repo == "" {
		return zero, fmt.Errorf("update source repo is not configured")
	}
	channel, err := NormalizeChannel(c.Channel)
	if err != nil {
		return zero, err
	}
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases?per_page=100", c.apiBase(), url.PathEscape(c.Owner), url.PathEscape(c.Repo))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return zero, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ship-updater")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return zero, fmt.Errorf("check releases: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return zero, checkStatusError(resp, body)
	}
	var releases []githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&releases); err != nil {
		return zero, fmt.Errorf("decode releases: %w", err)
	}
	best := -1
	var bestTag string
	for i, rel := range releases {
		if rel.Draft {
			continue
		}
		tag, err := normalizeTag(rel.TagName)
		if err != nil {
			continue
		}
		if channel == "stable" && (rel.Prerelease || semver.Prerelease(tag) != "") {
			continue
		}
		if best < 0 || semver.Compare(tag, bestTag) > 0 {
			best = i
			bestTag = tag
		}
	}
	if best < 0 {
		return zero, fmt.Errorf("no releases found for %s/%s on the %s channel", c.Owner, c.Repo, channel)
	}
	chosen := releases[best]
	chosen.TagName = bestTag
	return chosen, nil
}

func checkStatusError(resp *http.Response, body []byte) error {
	text := strings.TrimSpace(string(body))
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		rateLimited := resp.Header.Get("X-RateLimit-Remaining") == "0" || strings.Contains(strings.ToLower(text), "rate limit")
		if rateLimited {
			msg := "check releases: GitHub API rate limit exceeded"
			if reset := resp.Header.Get("X-RateLimit-Reset"); reset != "" {
				if unix, err := strconv.ParseInt(reset, 10, 64); err == nil {
					msg += " (resets " + time.Unix(unix, 0).UTC().Format(time.RFC3339) + ")"
				}
			}
			return fmt.Errorf("%s; set GITHUB_TOKEN or GH_TOKEN, or run gh auth login, then retry", msg)
		}
	}
	return fmt.Errorf("check releases: %s: %s", resp.Status, text)
}

// Check queries the release source and compares it with Current. It does not
// modify the installation.
func (c *Client) Check(ctx context.Context) (CheckResult, error) {
	now := c.now().UTC()
	res := CheckResult{CheckedAt: now.Format(time.RFC3339), Current: strings.TrimPrefix(c.Current, "v"), Channel: c.Channel}
	rel, err := c.resolveRelease(ctx)
	if err != nil {
		res.Error = err.Error()
		return res, err
	}
	res.Latest = rel.TagName
	cmp, err := compareVersion(c.Current, rel.TagName)
	if err != nil {
		res.Error = err.Error()
		return res, err
	}
	res.Available = cmp > 0
	return res, nil
}

// RunCheck performs a check and writes the result (including failures) to the
// local cache so background checks cannot hammer the network.
func (c *Client) RunCheck(ctx context.Context) (CheckResult, error) {
	res, err := c.Check(ctx)
	_ = SaveResult(res)
	return res, err
}

// CachePath is the local update check state file.
func CachePath() string { return filepath.Join(config.StateDir(), "update-check.json") }

// LoadResult reads the cached check result, returning a zero value when none
// exists yet.
func LoadResult() (CheckResult, error) {
	var res CheckResult
	b, err := os.ReadFile(CachePath())
	if os.IsNotExist(err) {
		return res, nil
	}
	if err != nil {
		return res, err
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return CheckResult{}, err
	}
	return res, nil
}

// SaveResult atomically replaces the cached check result.
func SaveResult(res CheckResult) error {
	b, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return fileutil.WriteFile(CachePath(), b, 0o644)
}

// ShouldCheck reports whether an automatic background check is due.
func ShouldCheck(g config.Global, current string, now time.Time) bool {
	if !g.Update.AutoCheck {
		return false
	}
	channel, err := NormalizeChannel(g.Update.Channel)
	if err != nil {
		channel = "stable"
	}
	res, err := LoadResult()
	if err != nil || res.CheckedAt == "" {
		return true
	}
	if res.Channel != channel {
		return true
	}
	if cur := strings.TrimPrefix(current, "v"); cur != "" && res.Current != "" && res.Current != cur {
		return true
	}
	checkedAt, err := time.Parse(time.RFC3339, res.CheckedAt)
	if err != nil {
		return true
	}
	return now.Sub(checkedAt) >= IntervalDuration(g.Update.CheckInterval)
}

// Summary renders a one-line cache status for the TUI and CLI.
func Summary(res CheckResult) string {
	if res.CheckedAt == "" {
		return "not checked yet"
	}
	if res.Error != "" {
		return "last check failed: " + strings.SplitN(res.Error, "\n", 2)[0]
	}
	if res.Available {
		return fmt.Sprintf("update available: %s (current %s)", res.Latest, res.Current)
	}
	if res.Latest != "" {
		return fmt.Sprintf("up to date: %s (latest %s)", res.Current, res.Latest)
	}
	return "up to date: " + res.Current
}
