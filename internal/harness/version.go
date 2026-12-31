package harness

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var versionPattern = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

// parseVersion returns nil when text has no major.minor.patch.
func parseVersion(text string) []int {
	found := versionPattern.FindStringSubmatch(text)
	if found == nil {
		return nil
	}
	version := make([]int, 0, len(found)-1)
	for _, part := range found[1:] {
		n, _ := strconv.Atoi(part)
		version = append(version, n)
	}
	return version
}

// CheckVersion refuses an installed agent older than MinVersion. A missing agent
// and an unreadable version pass.
func (h Harness) CheckVersion() error {
	if h.MinVersion == "" {
		return nil
	}
	installed := parseVersion(DetectVersion(h))
	if installed == nil || slices.Compare(installed, parseVersion(h.MinVersion)) >= 0 {
		return nil
	}
	return fmt.Errorf("%s %d.%d.%d is not supported; Bifrost needs %s or later. Replace it: run 'npm uninstall -g %s', then 'npm %s'",
		h.Label, installed[0], installed[1], installed[2], h.MinVersion, h.ReplacedPkg, strings.Join(h.NPMInstallArgs(), " "))
}
