// Package releasecheck finds out whether a newer OpenLune release is published,
// contacting the release endpoint at most once a day.
package releasecheck

import (
	"context"
	"encoding/json"
	"errors"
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
	URL    string
	Client *http.Client
}

// Check is a started comparison. Its request may still be in flight.
type Check struct {
	current string
	known   string
	latest  string
	done    chan struct{}
}

// Start begins a check when the last attempt is a day old, and otherwise
// reuses the newest release seen. Failures are silent: an unreadable record
// counts as none, and an attempt that cannot be recorded is not made, so a
// broken state directory cannot cause a request on every run.
func (c Checker) Start(ctx context.Context) *Check {
	check := &Check{
		current: c.Version,
		done:    make(chan struct{}),
	}

	if !releaseVersion.MatchString(c.Version) {
		close(check.done)

		return check
	}

	content, readErr := os.ReadFile(c.StatePath)
	if readErr == nil {
		check.known = strings.TrimSpace(string(content))
		check.latest = check.known
	}

	info, statErr := os.Stat(c.StatePath)
	now := time.Now()

	// A record from the future means the clock moved back; checking again
	// keeps it from suppressing checks until the clock catches up.
	if readErr == nil && statErr == nil && now.Sub(info.ModTime()) < interval && !info.ModTime().After(now) {
		close(check.done)

		return check
	}

	if err := c.record(check.known); err != nil {
		close(check.done)

		return check
	}

	go func() {
		defer close(check.done)

		latest, err := c.fetch(ctx)
		if err != nil {
			return
		}

		check.latest = latest
		_ = c.record(latest)
	}()

	return check
}

// Newer waits at most wait for a request in flight and returns the newest
// release when it is newer than the running build, otherwise "". A request
// still in flight is abandoned in favor of the release seen before.
func (c *Check) Newer(wait time.Duration) string {
	latest := c.known

	select {
	case <-c.done:
		latest = c.latest
	case <-time.After(wait):
	}

	if !releaseVersion.MatchString(latest) || !newer(latest, c.current) {
		return ""
	}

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
		return "", errors.New(response.Status)
	}

	var release struct {
		TagName string `json:"tag_name"`
	}

	if err := json.NewDecoder(response.Body).Decode(&release); err != nil {
		return "", err
	}

	if !releaseVersion.MatchString(release.TagName) {
		return "", errors.New("latest release has no version tag")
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
