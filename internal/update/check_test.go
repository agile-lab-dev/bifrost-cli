package update

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maximhq/bifrost/cli/internal/config"
)

func TestNonReleaseBuildsSendNoRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s", r.URL)
	}))
	t.Cleanup(server.Close)
	statePath := filepath.Join(t.TempDir(), "state.json")

	for _, version := range []string{"dev", "", "abc1234", "1.0.0", "v1.0.0-3-gabc1234", "v1.0.0-dirty", "v1.0.0-rc.1-3-gabc1234"} {
		if result := doCheck(server.URL, version, statePath); result != nil {
			t.Errorf("doCheck(%q) = %+v, want nil", version, result)
		}
		_, err := selfUpdate(io.Discard, server.URL, version)
		if err == nil || !strings.Contains(err.Error(), "not a release build") {
			t.Errorf("selfUpdate(%q) error = %v, want not a release build", version, err)
		}
	}
}

func TestPreReleaseBuildsUpdate(t *testing.T) {
	base := releaseServer(t, "v1.0.0", nil)
	result := doCheck(base, "v1.0.0-rc.1", filepath.Join(t.TempDir(), "state.json"))
	if result == nil || !result.UpdateAvailable {
		t.Fatalf("doCheck() = %+v, want an update to v1.0.0", result)
	}
}

func TestCachedVersionKeepsItsTimestamp(t *testing.T) {
	base := releaseServer(t, "v1.2.0", nil)
	statePath := filepath.Join(t.TempDir(), "state.json")
	save := func(age time.Duration) int64 {
		checked := time.Now().Add(-age).Unix()
		if err := config.SaveState(statePath, &config.State{LastKnownVersion: "v1.1.0", LastVersionCheck: checked}); err != nil {
			t.Fatalf("save state: %v", err)
		}
		return checked
	}

	checked := save(23 * time.Hour)
	result := doCheck(base, "v1.0.0", statePath)
	if result == nil || result.LatestVersion != "v1.1.0" || result.CheckedAt != checked {
		t.Fatalf("cached doCheck() = %+v, want v1.1.0 checked at %d", result, checked)
	}

	save(25 * time.Hour)
	if result = doCheck(base, "v1.0.0", statePath); result == nil || result.LatestVersion != "v1.2.0" {
		t.Fatalf("expired doCheck() = %+v, want v1.2.0", result)
	}
}
