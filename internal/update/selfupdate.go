package update

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// RunSelfUpdate downloads and replaces the current binary with the latest version,
// reporting progress to out. It reports whether it installed a new binary.
func RunSelfUpdate(out io.Writer, currentVersion string) (bool, error) {
	return selfUpdate(out, releasesURL, currentVersion)
}

// selfUpdate is RunSelfUpdate against the releases page at base.
func selfUpdate(out io.Writer, base, currentVersion string) (bool, error) {
	if !isReleaseBuild(currentVersion) {
		return false, fmt.Errorf("not a release build (version %q): install a release to update", currentVersion)
	}
	fmt.Fprintln(out, "Checking latest bifrost version...")
	latest, err := fetchLatestVersion(base)
	if err != nil {
		return false, fmt.Errorf("check latest version: %w", err)
	}

	if !isNewer(latest, currentVersion) {
		fmt.Fprintf(out, "Already up to date (%s).\n", currentVersion)
		return false, nil
	}

	fmt.Fprintf(out, "Updating bifrost from %s to %s...\n", currentVersion, latest)

	binaryName := "bifrost"
	if runtime.GOOS == "windows" {
		binaryName = "bifrost.exe"
	}
	// Asset names match .goreleaser.yaml.
	asset := "bifrost_" + runtime.GOOS + "_" + runtime.GOARCH + filepath.Ext(binaryName)
	release := base + "/download/" + latest + "/"
	downloadURL, checksumURL := release+asset, release+"checksums.txt"
	fmt.Fprintf(out, "Resolved update artifact: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	targetPath, err := resolveManagedBinaryTarget(binaryName)
	if err != nil {
		return false, fmt.Errorf("resolve managed binary path: %w", err)
	}
	fmt.Fprintf(out, "Managed binary target: %s\n", targetPath)

	// Download to the OS temp directory first so partial downloads never touch
	// the managed install location.
	tmpFile, err := os.CreateTemp("", ".bifrost-update-*")
	if err != nil {
		return false, fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	fmt.Fprintf(out, "Temporary download path: %s\n", tmpPath)

	actualHash, err := downloadBinary(out, downloadURL, tmpFile)
	if err != nil {
		return false, err
	}

	// Verify checksum (mandatory — refuse to install unverified binaries)
	fmt.Fprintf(out, "Fetching checksum from %s\n", checksumURL)
	expectedHash, err := fetchChecksum(checksumURL, asset)
	if err != nil {
		return false, fmt.Errorf("checksum verification failed: %w", err)
	}
	if actualHash != expectedHash {
		return false, fmt.Errorf("checksum mismatch: expected %s, got %s", expectedHash, actualHash)
	}
	fmt.Fprintln(out, "Checksum verified.")

	if err := replaceBinary(out, tmpPath, targetPath); err != nil {
		return false, err
	}

	fmt.Fprintf(out, "Updated bifrost from %s to %s. Please restart.\n", currentVersion, latest)
	return true, nil
}

// downloadBinary downloads url into file, which it closes, and returns the
// SHA-256 of what it wrote.
func downloadBinary(out io.Writer, url string, file *os.File) (string, error) {
	defer func() { _ = file.Close() }()
	// Download binary (use a generous timeout for large binaries)
	downloadClient := &http.Client{Timeout: 5 * time.Minute}
	fmt.Fprintf(out, "Downloading update from %s\n", url)
	resp, err := get(downloadClient, url)
	if err != nil {
		return "", fmt.Errorf("download binary: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download binary: status %d", resp.StatusCode)
	}

	hasher := sha256.New()
	progress := newProgressLogger(out, resp.ContentLength)
	defer progress.Finish()
	writer := io.MultiWriter(file, hasher, progress)

	if _, err := io.Copy(writer, resp.Body); err != nil {
		return "", fmt.Errorf("write binary: %w", err)
	}
	progress.Finish()
	if err := file.Sync(); err != nil {
		return "", fmt.Errorf("sync binary: %w", err)
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// replaceBinary replaces the binary at targetPath with the one at downloadPath,
// keeping its permissions.
func replaceBinary(out io.Writer, downloadPath, targetPath string) error {
	// Preserve permissions from old binary
	fmt.Fprintln(out, "Preserving executable permissions...")
	info, err := os.Stat(targetPath)
	if err != nil {
		return fmt.Errorf("stat target binary: %w", err)
	}
	stagePath, err := stageUpdateBinary(downloadPath, targetPath, info.Mode())
	if err != nil {
		return fmt.Errorf("stage binary: %w", err)
	}
	defer func() { _ = os.Remove(stagePath) }()
	if err := os.Chmod(stagePath, info.Mode()); err != nil {
		return fmt.Errorf("set permissions: %w", err)
	}

	// Atomic replace: rename new over old
	fmt.Fprintf(out, "Replacing binary at %s\n", targetPath)
	if err := atomicReplace(targetPath, stagePath); err != nil {
		return fmt.Errorf("replace binary: %w", err)
	}
	return nil
}

type progressLogger struct {
	out        io.Writer
	total      int64
	written    int64
	lastReport time.Time
	finished   bool
	mu         sync.Mutex
}

func newProgressLogger(out io.Writer, total int64) *progressLogger {
	return &progressLogger{
		out:        out,
		total:      total,
		lastReport: time.Now(),
	}
}

// Write records downloaded bytes and periodically prints a progress line.
func (p *progressLogger) Write(data []byte) (int, error) {
	n := len(data)

	p.mu.Lock()
	defer p.mu.Unlock()

	p.written += int64(n)
	now := time.Now()
	if now.Sub(p.lastReport) >= time.Second {
		fmt.Fprintln(p.out, p.statusLine())
		p.lastReport = now
	}

	return n, nil
}

// Finish prints the final progress line once the download completes.
func (p *progressLogger) Finish() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.finished {
		return
	}
	p.finished = true
	fmt.Fprintln(p.out, p.statusLine())
}

func (p *progressLogger) statusLine() string {
	if p.total > 0 {
		pct := float64(p.written) * 100 / float64(p.total)
		return fmt.Sprintf("Download progress: %.1f%% (%s/%s)", pct, formatBytes(p.written), formatBytes(p.total))
	}
	return fmt.Sprintf("Download progress: %s", formatBytes(p.written))
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for value := n / unit; value >= unit; value /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func resolveManagedBinaryTarget(binaryName string) (string, error) {
	execPath, err := os.Executable()
	if err == nil {
		if resolved, resolveErr := filepath.EvalSymlinks(execPath); resolveErr == nil {
			execPath = resolved
		}
		if isWrapperManagedBinaryPath(execPath, binaryName) {
			return execPath, nil
		}
		// If the running binary has the expected name, update it in place
		// even if it's not under a wrapper-managed path.
		if filepath.Base(execPath) == binaryName {
			return execPath, nil
		}
	}

	return bifrostCLIManagedBinaryPath(binaryName)
}

func bifrostCLIManagedBinaryPath(binaryName string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".bifrost", "bin", binaryName), nil
}

func isWrapperManagedBinaryPath(path, binaryName string) bool {
	if path == "" {
		return false
	}

	cleanPath := filepath.Clean(path)
	homePath, err := bifrostCLIManagedBinaryPath(binaryName)
	if err == nil && cleanPath == filepath.Clean(homePath) {
		return true
	}

	cacheRoot, err := wrapperCacheRoot()
	if err != nil {
		return false
	}
	cachePrefix := filepath.Clean(filepath.Join(cacheRoot, "bifrost")) + string(os.PathSeparator)
	if !strings.HasPrefix(cleanPath, cachePrefix) {
		return false
	}

	base := filepath.Base(cleanPath)
	if base == binaryName {
		return true
	}
	return strings.HasPrefix(base, binaryName+"-")
}

func wrapperCacheRoot() (string, error) {
	switch runtime.GOOS {
	case "linux":
		if xdg := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME")); xdg != "" {
			return xdg, nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".cache"), nil
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Caches"), nil
	case "windows":
		if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
			return localAppData, nil
		}
		userProfile := strings.TrimSpace(os.Getenv("USERPROFILE"))
		if userProfile == "" {
			return "", fmt.Errorf("userprofile is not set")
		}
		return filepath.Join(userProfile, "AppData", "Local"), nil
	default:
		return "", fmt.Errorf("unsupported platform %s", runtime.GOOS)
	}
}

func stageUpdateBinary(downloadPath, targetPath string, mode os.FileMode) (string, error) {
	stageFile, err := os.CreateTemp(filepath.Dir(targetPath), ".bifrost-stage-*")
	if err != nil {
		return "", err
	}
	stagePath := stageFile.Name()

	src, err := os.Open(downloadPath)
	if err != nil {
		_ = stageFile.Close()
		_ = os.Remove(stagePath)
		return "", err
	}
	defer func() { _ = src.Close() }()

	if _, err := io.Copy(stageFile, src); err != nil {
		_ = stageFile.Close()
		_ = os.Remove(stagePath)
		return "", err
	}
	if err := stageFile.Sync(); err != nil {
		_ = stageFile.Close()
		_ = os.Remove(stagePath)
		return "", err
	}
	if err := stageFile.Close(); err != nil {
		_ = os.Remove(stagePath)
		return "", err
	}
	if err := os.Chmod(stagePath, mode); err != nil {
		_ = os.Remove(stagePath)
		return "", err
	}
	return stagePath, nil
}

// fetchChecksum returns the SHA-256 of asset from the sha256sum-format file at url.
func fetchChecksum(url, asset string) (string, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := get(client, url)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return "", err
	}

	for line := range strings.Lines(string(body)) {
		if fields := strings.Fields(line); len(fields) == 2 && fields[1] == asset {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("no checksum for %s", asset)
}
