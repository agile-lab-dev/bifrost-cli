package update

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

func TestResolveManagedBinaryTargetFallsBackToCLIInstallLocation(t *testing.T) {
	home := t.TempDir()
	testenv.SetHome(t, home)

	binaryName := "bifrost"
	if runtime.GOOS == "windows" {
		binaryName = "bifrost.exe"
	}

	got, err := bifrostCLIManagedBinaryPath(binaryName)
	if err != nil {
		t.Fatalf("bifrostCLIManagedBinaryPath() error = %v", err)
	}

	want := filepath.Join(home, ".bifrost", "bin", binaryName)
	if got != want {
		t.Fatalf("bifrostCLIManagedBinaryPath() = %q, want %q", got, want)
	}
}

func TestIsWrapperManagedBinaryPathMatchesCLIInstallLocation(t *testing.T) {
	home := t.TempDir()
	testenv.SetHome(t, home)

	binaryName := "bifrost"
	if runtime.GOOS == "windows" {
		binaryName = "bifrost.exe"
	}

	path := filepath.Join(home, ".bifrost", "bin", binaryName)
	if !isWrapperManagedBinaryPath(path, binaryName) {
		t.Fatalf("expected %q to be recognized as wrapper-managed", path)
	}
}

func TestIsWrapperManagedBinaryPathMatchesCacheInstallLocation(t *testing.T) {
	if runtime.GOOS == "windows" {
		localAppData := t.TempDir()
		t.Setenv("LOCALAPPDATA", localAppData)
		path := filepath.Join(localAppData, "bifrost", "v1.2.3", "bin", "bifrost.exe-0")
		if !isWrapperManagedBinaryPath(path, "bifrost.exe") {
			t.Fatalf("expected %q to be recognized as wrapper-managed cache path", path)
		}
		return
	}

	home := t.TempDir()
	testenv.SetHome(t, home)
	if runtime.GOOS == "linux" {
		xdg := filepath.Join(home, ".custom-cache")
		t.Setenv("XDG_CACHE_HOME", xdg)
		path := filepath.Join(xdg, "bifrost", "v1.2.3", "bin", "bifrost-0")
		if !isWrapperManagedBinaryPath(path, "bifrost") {
			t.Fatalf("expected %q to be recognized as wrapper-managed cache path", path)
		}
		return
	}

	path := filepath.Join(home, "Library", "Caches", "bifrost", "v1.2.3", "bin", "bifrost-0")
	if !isWrapperManagedBinaryPath(path, "bifrost") {
		t.Fatalf("expected %q to be recognized as wrapper-managed cache path", path)
	}
}

func TestStageUpdateBinaryCopiesIntoTargetDirectory(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	targetDir := filepath.Join(root, ".bifrost", "bin")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatalf("mkdir target dir: %v", err)
	}

	downloadPath := filepath.Join(t.TempDir(), "downloaded-bifrost")
	if err := os.WriteFile(downloadPath, []byte("new-binary"), 0o600); err != nil {
		t.Fatalf("write download: %v", err)
	}

	targetPath := filepath.Join(targetDir, "bifrost")
	stagePath, err := stageUpdateBinary(downloadPath, targetPath, 0o755)
	if err != nil {
		t.Fatalf("stageUpdateBinary() error = %v", err)
	}

	if filepath.Dir(stagePath) != targetDir {
		t.Fatalf("stage path dir = %q, want %q", filepath.Dir(stagePath), targetDir)
	}
	if got, err := os.ReadFile(stagePath); err != nil {
		t.Fatalf("read staged file: %v", err)
	} else if string(got) != "new-binary" {
		t.Fatalf("staged file contents = %q, want %q", string(got), "new-binary")
	}
}

// releaseServer serves a GitHub releases page: /latest redirects to the tag page of
// latest, or to the list when latest is empty, and files are served by path.
func releaseServer(t *testing.T, latest string, files map[string]string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			target := "/"
			if latest != "" {
				target = "/tag/" + latest
			}
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		body, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func releaseBinaryName() string {
	if runtime.GOOS == "windows" {
		return "bifrost.exe"
	}
	return "bifrost"
}

func releaseAsset() string {
	return "bifrost_" + runtime.GOOS + "_" + runtime.GOARCH + filepath.Ext(releaseBinaryName())
}

func releaseArtifactPath(version string) string {
	return "/download/" + version + "/" + releaseAsset()
}

const checksumsPath = "/download/v1.1.0/checksums.txt"

// checksums is a checksums.txt that lists another asset before this platform's.
func checksums(hash string) string {
	return strings.Repeat("1", 64) + "  install.sh\n" + hash + "  " + releaseAsset() + "\n"
}

// selfUpdateDirs gives the update a temporary home and temporary directory and returns
// the managed binary path and that directory. The test binary has another name, so it
// is never the target.
func selfUpdateDirs(t *testing.T) (target, tmp string) {
	t.Helper()
	home, tmp := t.TempDir(), t.TempDir()
	testenv.SetHome(t, home)
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, tmp)
	}
	return filepath.Join(home, ".bifrost", "bin", releaseBinaryName()), tmp
}

func installBinary(t *testing.T, target string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(target, []byte("old-binary"), 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}
	if err := os.Chmod(target, 0o750); err != nil {
		t.Fatalf("chmod target: %v", err)
	}
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func sha256Hex(data string) string {
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:])
}

func TestSelfUpdateReplacesManagedBinary(t *testing.T) {
	target, tmp := selfUpdateDirs(t)
	installBinary(t, target)
	artifact := releaseArtifactPath("v1.1.0")
	base := releaseServer(t, "v1.1.0", map[string]string{
		artifact:      "new-binary",
		checksumsPath: checksums(sha256Hex("new-binary")),
	})

	var out bytes.Buffer
	if installed, err := selfUpdate(&out, base, "v1.0.0"); !installed || err != nil {
		t.Fatalf("selfUpdate() = %t, %v\n%s", installed, err, out.String())
	}

	if got, err := os.ReadFile(target); err != nil || string(got) != "new-binary" {
		t.Fatalf("target = %q, %v, want new-binary", got, err)
	}
	if info, err := os.Stat(target); err != nil {
		t.Fatalf("stat target: %v", err)
	} else if runtime.GOOS != "windows" && info.Mode().Perm() != 0o750 {
		t.Fatalf("target mode = %o, want 750", info.Mode().Perm())
	}
	if got := dirNames(t, filepath.Dir(target)); !slices.Equal(got, []string{releaseBinaryName()}) {
		t.Fatalf("install directory = %v, want only the binary", got)
	}
	if got := dirNames(t, tmp); len(got) != 0 {
		t.Fatalf("temporary files left: %v", got)
	}

	lines := strings.Split(out.String(), "\n")
	const temporary = "Temporary download path: "
	for i, line := range lines {
		if path, ok := strings.CutPrefix(line, temporary); ok {
			if !strings.HasPrefix(path, filepath.Join(tmp, ".bifrost-update-")) {
				t.Fatalf("temporary download path = %q, want one in %q", path, tmp)
			}
			lines[i] = temporary + "TMP"
		}
	}
	want := []string{
		"Checking latest bifrost version...",
		"Updating bifrost from v1.0.0 to v1.1.0...",
		"Resolved update artifact: " + runtime.GOOS + "/" + runtime.GOARCH,
		"Managed binary target: " + target,
		temporary + "TMP",
		"Downloading update from " + base + artifact,
		"Download progress: 100.0% (10 B/10 B)",
		"Fetching checksum from " + base + checksumsPath,
		"Checksum verified.",
		"Preserving executable permissions...",
		"Replacing binary at " + target,
		"Updated bifrost from v1.0.0 to v1.1.0. Please restart.",
		"",
	}
	if !slices.Equal(lines, want) {
		t.Fatalf("output = %q, want %q", lines, want)
	}
}

func TestSelfUpdateKeepsCurrentVersion(t *testing.T) {
	target, _ := selfUpdateDirs(t)
	installBinary(t, target)
	base := releaseServer(t, "v1.0.0", nil)

	var out bytes.Buffer
	if installed, err := selfUpdate(&out, base, "v1.0.0"); installed || err != nil {
		t.Fatalf("selfUpdate() = %t, %v, want nothing installed", installed, err)
	}
	want := "Checking latest bifrost version...\nAlready up to date (v1.0.0).\n"
	if out.String() != want {
		t.Fatalf("output = %q, want %q", out.String(), want)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "old-binary" {
		t.Fatalf("target = %q, %v, want it unchanged", got, err)
	}
}

func TestSelfUpdateFailuresLeaveTheBinary(t *testing.T) {
	artifact := releaseArtifactPath("v1.1.0")
	wrong := strings.Repeat("0", 64)
	other := strings.Repeat("1", 64) + "  install.sh\n"
	for _, test := range []struct {
		name   string
		latest string
		files  map[string]string
		want   string
	}{
		{"no release", "", nil, "check latest version: version check: no published release"},
		{"bad tag", "nightly", nil, "check latest version: version check: no published release"},
		{"download", "v1.1.0", nil, "download binary: status 404"},
		{"no checksums", "v1.1.0", map[string]string{artifact: "new-binary"}, "checksum verification failed: status 404"},
		{
			"no entry", "v1.1.0",
			map[string]string{artifact: "new-binary", checksumsPath: other},
			"checksum verification failed: no checksum for " + releaseAsset(),
		},
		{
			"wrong checksum", "v1.1.0",
			map[string]string{artifact: "new-binary", checksumsPath: checksums(wrong)},
			"checksum mismatch: expected " + wrong + ", got " + sha256Hex("new-binary"),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			target, tmp := selfUpdateDirs(t)
			installBinary(t, target)

			_, err := selfUpdate(io.Discard, releaseServer(t, test.latest, test.files), "v1.0.0")
			if err == nil || err.Error() != test.want {
				t.Fatalf("selfUpdate() error = %v, want %q", err, test.want)
			}
			if got, err := os.ReadFile(target); err != nil || string(got) != "old-binary" {
				t.Fatalf("target = %q, %v, want it unchanged", got, err)
			}
			if got := dirNames(t, filepath.Dir(target)); !slices.Equal(got, []string{releaseBinaryName()}) {
				t.Fatalf("install directory = %v, want only the binary", got)
			}
			if got := dirNames(t, tmp); len(got) != 0 {
				t.Fatalf("temporary files left: %v", got)
			}
		})
	}
}

func TestSelfUpdateNeedsAnInstalledBinary(t *testing.T) {
	target, _ := selfUpdateDirs(t)
	artifact := releaseArtifactPath("v1.1.0")
	base := releaseServer(t, "v1.1.0", map[string]string{
		artifact:      "new-binary",
		checksumsPath: checksums(sha256Hex("new-binary")),
	})

	_, err := selfUpdate(io.Discard, base, "v1.0.0")
	if err == nil || !strings.HasPrefix(err.Error(), "stat target binary: ") {
		t.Fatalf("selfUpdate() error = %v, want a stat failure", err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("target was created: %v", err)
	}
}
