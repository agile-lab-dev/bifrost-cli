// Package update checks for a newer CLI version and installs it after verifying its checksum.
package update

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
)

const (
	// ReleasesURL is where releases are published.
	ReleasesURL    = "https://github.com/agile-lab-dev/bifrost-cli/releases"
	checkInterval  = 24 * time.Hour
	requestTimeout = 3 * time.Second
)

var (
	releaseVersion = regexp.MustCompile(`^v\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)
	// sourceBuildSuffix is what git describe adds to builds that are not at a clean tag.
	sourceBuildSuffix = regexp.MustCompile(`-\d+-g[0-9a-f]+(-dirty)?$|-dirty$`)
)

// isReleaseBuild reports whether version is a published tag. Other builds never update.
func isReleaseBuild(version string) bool {
	return releaseVersion.MatchString(version) && !sourceBuildSuffix.MatchString(version)
}

// CheckResult holds the outcome of a version check.
type CheckResult struct {
	CurrentVersion  string
	LatestVersion   string
	UpdateAvailable bool
	CheckedAt       int64
}

// CheckInBackground starts a goroutine that checks for a newer CLI version
// and returns the result on the returned channel. The channel receives nil
// if no check was performed or if any error occurred (silent fail).
func CheckInBackground(currentVersion, statePath string) <-chan *CheckResult {
	ch := make(chan *CheckResult, 1)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				ch <- nil
			}
		}()

		result := doCheck(ReleasesURL, currentVersion, statePath)
		ch <- result
	}()

	return ch
}

func doCheck(base, currentVersion, statePath string) *CheckResult {
	if !isReleaseBuild(currentVersion) {
		return nil
	}
	if envSet(envvar.NoUpdateCheck) {
		return nil
	}

	// Try cached version from state
	state, err := config.LoadState(statePath)
	if err == nil && state.LastKnownVersion != "" {
		if time.Since(time.Unix(state.LastVersionCheck, 0)) < checkInterval {
			result := compareVersions(currentVersion, state.LastKnownVersion)
			// The caller stores CheckedAt: keep it, or the cache never expires.
			result.CheckedAt = state.LastVersionCheck
			return result
		}
	}

	// Fetch latest version
	latest, err := fetchLatestVersion(base)
	if err != nil {
		return nil
	}

	return compareVersions(currentVersion, latest)
}

// fetchLatestVersion returns the tag that base/latest redirects to. Unlike the
// GitHub API it has no rate limit, and it skips pre-releases.
func fetchLatestVersion(base string) (string, error) {
	client := &http.Client{
		Timeout:       requestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := get(client, base+"/latest")
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusFound {
		return "", fmt.Errorf("version check: status %d", resp.StatusCode)
	}

	// Without a release, GitHub redirects to the list instead of a tag.
	_, tag, _ := strings.Cut(resp.Header.Get("Location"), "/tag/")
	if !releaseVersion.MatchString(tag) {
		return "", fmt.Errorf("version check: no published release")
	}
	return tag, nil
}

func compareVersions(current, latest string) *CheckResult {
	result := &CheckResult{
		CurrentVersion:  current,
		LatestVersion:   latest,
		UpdateAvailable: isNewer(latest, current),
		CheckedAt:       time.Now().Unix(),
	}
	return result
}

// get is client.Get with an explicit context.
func get(client *http.Client, url string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return client.Do(request)
}

type parsedVersion struct {
	nums       [3]int
	prerelease string // empty for stable releases
}

// isNewer returns true if a is newer than b. Both should be "vX.Y.Z" or
// "vX.Y.Z-prerelease" format. Per SemVer, a stable release is newer than a
// prerelease with the same major.minor.patch.
func isNewer(a, b string) bool {
	av := parseVersion(a)
	bv := parseVersion(b)
	if av == nil || bv == nil {
		return false
	}
	for i := 0; i < 3; i++ {
		if av.nums[i] > bv.nums[i] {
			return true
		}
		if av.nums[i] < bv.nums[i] {
			return false
		}
	}
	// Same major.minor.patch: stable > prerelease
	if av.prerelease == "" && bv.prerelease != "" {
		return true
	}
	return false
}

func parseVersion(v string) *parsedVersion {
	v = strings.TrimPrefix(v, "v")
	var pre string
	if idx := strings.Index(v, "-"); idx != -1 {
		pre = v[idx+1:]
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return nil
	}
	var nums [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		nums[i] = n
	}
	return &parsedVersion{nums: nums, prerelease: pre}
}

func envSet(key string) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	return v == "1" || v == "true"
}
