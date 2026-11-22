// Package releasecheck finds out whether a newer OpenLune release is published,
// contacting the release endpoint at most once a day.
package releasecheck

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// GitHubLatestRelease answers with the newest published release, excluding
// drafts and prereleases.
const GitHubLatestRelease = "https://api.github.com/repos/dominikbraun/openlune/releases/latest"

const interval = 24 * time.Hour

// releaseVersion matches the tags the release workflow publishes. Development
// builds report "dev" or a pseudo-version, which never match.
var releaseVersion = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// Checker compares the running build with the newest published release.
type Checker struct {
	// Version is the running build's version. Only release builds check.
	Version string
	// StatePath records the newest release seen; its modification time is the
	// last check attempt.
	StatePath string
	// URL answers like the GitHub latest-release endpoint.
	URL string
	// Client sends the request. Its timeout bounds how long Newer can delay
	// the caller.
	Client *http.Client
}

// Newer returns the newest published release when it is newer than the running
// build, otherwise "". It asks URL only when the last attempt is a day old, and
// otherwise reuses the newest release seen. Failures are silent: an unreadable
// record counts as none, a failed request keeps the release seen before, and an
// attempt that cannot be recorded is not made, so a broken state directory
// cannot cause a request on every run.
func (c Checker) Newer(ctx context.Context) string {
	if !releaseVersion.MatchString(c.Version) {
		return ""
	}

	latest := c.latest(ctx)

	if !releaseVersion.MatchString(latest) || !newer(latest, c.Version) {
		return ""
	}

	return latest
}

func (c Checker) latest(ctx context.Context) string {
	var known string

	content, readErr := os.ReadFile(c.StatePath)
	if readErr == nil {
		known = strings.TrimSpace(string(content))
	}

	now := time.Now()
	info, statErr := os.Stat(c.StatePath)

	// A record from the future means the clock moved back; checking again
	// keeps it from suppressing checks until the clock catches up.
	if readErr == nil && statErr == nil && now.Sub(info.ModTime()) < interval && !info.ModTime().After(now) {
		return known
	}

	// Recording the attempt first keeps an interrupted request from being
	// repeated on the next run.
	if err := c.record(known); err != nil {
		return known
	}

	latest, err := c.fetch(ctx)
	if err != nil {
		return known
	}

	_ = c.record(latest)

	return latest
}

func (c Checker) record(latest string) error {
	if err := os.MkdirAll(filepath.Dir(c.StatePath), 0o700); err != nil {
		return err
	}

	return os.WriteFile(c.StatePath, []byte(latest+"\n"), 0o600)
}

func (c Checker) fetch(ctx context.Context) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return "", err
	}

	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "openlune/"+c.Version)

	response, err := c.Client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch latest release from %s: %s", c.URL, response.Status)
	}

	var release struct {
		TagName string `json:"tag_name"`
	}

	if err := json.NewDecoder(response.Body).Decode(&release); err != nil {
		return "", fmt.Errorf("decode latest release from %s: %w", c.URL, err)
	}

	if !releaseVersion.MatchString(release.TagName) {
		return "", fmt.Errorf("latest release from %s has tag %q, not a release version", c.URL, release.TagName)
	}

	return release.TagName, nil
}

// newer compares two release versions by their numeric components.
func newer(candidate, current string) bool {
	candidateParts := releaseVersion.FindStringSubmatch(candidate)[1:]
	currentParts := releaseVersion.FindStringSubmatch(current)[1:]

	for index := range candidateParts {
		// The pattern admits only digits; overflow would need a 19-digit tag.
		candidateNumber, _ := strconv.ParseUint(candidateParts[index], 10, 64)
		currentNumber, _ := strconv.ParseUint(currentParts[index], 10, 64)

		if candidateNumber != currentNumber {
			return candidateNumber > currentNumber
		}
	}

	return false
}
