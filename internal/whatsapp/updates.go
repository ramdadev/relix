package whatsapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/matramdans/relix/internal/update"
	"github.com/matramdans/relix/internal/version"
)

const (
	updatesKey    = "updates"
	updateEvery   = 24 * time.Hour
	updateRetry   = time.Hour // after a failure
	updateTimeout = 5 * time.Second
	releasePage   = "https://github.com/ramdadev/relix/releases/tag/v"
)

var latestReleaseURL = "https://api.github.com/repos/ramdadev/relix/releases/latest"

var updateClient = &http.Client{Timeout: updateTimeout}

// updateState is stored in relix_settings, so a restart doesn't ask GitHub again.
type updateState struct {
	Off       bool      `json:"off"`
	Latest    string    `json:"latest"`
	CheckedAt time.Time `json:"checked_at"`
	Asked     bool      `json:"asked,omitempty"` // someone looked by hand while Off, so the answer may be shown
}

type updateLog struct {
	mu         sync.Mutex
	state      updateState
	installing sync.Mutex
}

// Updates tells whether a newer release of Relix exists.
type Updates struct {
	Current   string     `json:"current"`
	Supported bool       `json:"supported"` // false for a build that isn't a release
	Enabled   bool       `json:"enabled"`
	Available bool       `json:"available"`
	Latest    string     `json:"latest,omitempty"`
	URL       string     `json:"url,omitempty"` // the release notes
	CheckedAt *time.Time `json:"checked_at,omitempty"`
	Problem   string     `json:"install_problem,omitempty"` // why Relix can't install the new one itself
	Failed    string     `json:"install_failed,omitempty"`  // why the last update was undone
}

var ErrNoUpdate = errors.New("that version isn't available")

// ErrOwnBuild means there is no version number to compare with the releases.
var ErrOwnBuild = errors.New("this build has no version number to compare")

// ErrUpdateCheck means GitHub gave no useful answer.
var ErrUpdateCheck = errors.New("GitHub didn't answer, so try again later")

var errInstalling = errors.New("an update is already being installed")

func (m *Manager) Updates() Updates {
	m.updates.mu.Lock()
	s := m.updates.state
	m.updates.mu.Unlock()
	_, supported := parseVersion(version.Version)
	u := Updates{Failed: update.Failed, Current: version.Version, Supported: supported, Enabled: !s.Off}
	if !supported || s.Off && !s.Asked || s.Latest == "" {
		return u
	}
	checked := s.CheckedAt.UTC()
	u.Latest, u.URL, u.CheckedAt = s.Latest, releasePage+s.Latest, &checked
	u.Available = newerVersion(s.Latest, version.Version)
	if u.Available {
		u.Problem = update.Problem()
	}
	return u
}

// InstallUpdate puts the latest version in place. It runs after the next start.
func (m *Manager) InstallUpdate(ctx context.Context, wanted string) error {
	if !m.updates.installing.TryLock() {
		return errInstalling
	}
	defer m.updates.installing.Unlock()
	if u := m.Updates(); !u.Available || u.Latest != wanted {
		return ErrNoUpdate
	}
	slog.Info("installing a new version", "from", version.Version, "to", wanted)
	return update.Install(ctx, wanted)
}

// SetUpdates turns looking for new releases on or off. Turning it on looks at once.
func (m *Manager) SetUpdates(ctx context.Context, enabled bool) (Updates, error) {
	if err := m.changeUpdates(ctx, func(s *updateState) { s.Off, s.Asked = !enabled, false }); err != nil {
		return Updates{}, err
	}
	m.checkUpdates(ctx)
	return m.Updates(), nil
}

// CheckUpdates asks GitHub right away, because someone wants to know. That also works while the
// daily check is off.
func (m *Manager) CheckUpdates(ctx context.Context) (Updates, error) {
	if _, ok := parseVersion(version.Version); !ok {
		return Updates{}, ErrOwnBuild
	}
	if err := m.askGitHub(ctx); err != nil {
		slog.Warn("looking for a new version failed", "err", err)
		return Updates{}, ErrUpdateCheck
	}
	return m.Updates(), nil
}

func (m *Manager) askGitHub(ctx context.Context) error {
	latest, err := latestRelease(ctx)
	if err != nil {
		return err
	}
	return m.changeUpdates(ctx, func(s *updateState) {
		s.Latest, s.CheckedAt, s.Asked = latest, time.Now().UTC(), s.Off
	})
}

func (m *Manager) changeUpdates(ctx context.Context, change func(*updateState)) error {
	m.updates.mu.Lock()
	defer m.updates.mu.Unlock()
	next := m.updates.state
	change(&next)
	if err := m.saveSetting(ctx, updatesKey, next); err != nil {
		return err
	}
	m.updates.state = next
	return nil
}

func (m *Manager) startUpdateChecks(ctx context.Context) error {
	if _, err := m.loadSetting(ctx, updatesKey, &m.updates.state); err != nil {
		return fmt.Errorf("load update settings: %w", err)
	}
	if _, ok := parseVersion(version.Version); !ok {
		return nil
	}
	go func() {
		ticker := time.NewTicker(updateRetry)
		defer ticker.Stop()
		for {
			m.checkUpdates(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return nil
}

// checkUpdates asks GitHub for the latest release if that is allowed and was last done a day ago.
// Failing is normal, for example on a server without internet access.
func (m *Manager) checkUpdates(ctx context.Context) {
	if _, ok := parseVersion(version.Version); !ok {
		return
	}
	m.updates.mu.Lock()
	s := m.updates.state
	m.updates.mu.Unlock()
	if age := time.Since(s.CheckedAt); s.Off || age >= 0 && age < updateEvery {
		return
	}
	if err := m.askGitHub(ctx); err != nil {
		slog.Debug("looking for a new version failed", "err", err)
	}
}

func latestRelease(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestReleaseURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "relix") // GitHub requires one
	resp, err := updateClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&release); err != nil {
		return "", err
	}
	v, ok := parseVersion(release.Tag)
	if !ok {
		return "", fmt.Errorf("unexpected release name %q", release.Tag)
	}
	return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]), nil
}

var versionPattern = regexp.MustCompile(`^v?(\d{1,9})\.(\d{1,9})\.(\d{1,9})$`)

// parseVersion reads a release such as 1.2.3 or v1.2.3; anything else, such as dev, isn't one.
func parseVersion(text string) (v [3]int, ok bool) {
	parts := versionPattern.FindStringSubmatch(text)
	if parts == nil {
		return v, false
	}
	for i := range v {
		v[i], _ = strconv.Atoi(parts[i+1])
	}
	return v, true
}

func newerVersion(a, b string) bool {
	x, okA := parseVersion(a)
	y, okB := parseVersion(b)
	if !okA || !okB {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}
