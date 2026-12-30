package command

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var exitConstant = regexp.MustCompile(`(?m)^(?:\t|const )Exit\w+\s*= (\d+)\s*(?://.*)?$`)

// TestDocsExitCodes fails on an exit code that help and the site do not list.
func TestDocsExitCodes(t *testing.T) {
	root, err := os.ReadFile("root.go")
	if err != nil {
		t.Fatal(err)
	}
	var declared, listed []string
	for _, match := range exitConstant.FindAllStringSubmatch(string(root), -1) {
		declared = append(declared, match[1])
	}
	for _, exit := range helpExitCodes {
		listed = append(listed, strconv.Itoa(exit.code))
	}
	if !slices.Equal(declared, listed) {
		t.Errorf("root.go declares exit codes %v, helpExitCodes lists %v", declared, listed)
	}
}

// outsideLinks are the absolute links to the site and to files of the repository.
// The site's build checks the relative ones.
var outsideLinks = regexp.MustCompile(`https://(agile-lab-dev\.github\.io/bifrost-cli|github\.com/agile-lab-dev/bifrost-cli/blob/main)/([^\s)\]>"'#\x60]*)(?:#([a-z0-9_-]+))?`)

var (
	fencedBlock  = regexp.MustCompile("(?ms)^ *```.*?^ *```")
	markdownLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	heading      = regexp.MustCompile(`(?m)^#{1,6} +(.+)$`)
	notSlugged   = regexp.MustCompile(`[^\p{L}\p{N} _-]`)
)

// anchors are the fragments of the headings of a Markdown file, as GitHub and
// the site name them.
func anchors(body string) []string {
	var found []string
	seen := map[string]int{}
	body = markdownLink.ReplaceAllString(fencedBlock.ReplaceAllString(body, ""), "$1")
	for _, match := range heading.FindAllStringSubmatch(body, -1) {
		slug := notSlugged.ReplaceAllString(strings.ToLower(strings.TrimSpace(match[1])), "")
		slug = strings.ReplaceAll(slug, " ", "-")
		if n := seen[slug]; n > 0 {
			found = append(found, slug+"-"+strconv.Itoa(n))
		} else {
			found = append(found, slug)
		}
		seen[slug]++
	}
	return found
}

func TestDocsOutsideLinks(t *testing.T) {
	for _, page := range append(docsPages(t), "../../CONTRIBUTING.md") {
		body, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range outsideLinks.FindAllStringSubmatch(string(body), -1) {
			// A sentence may end right after a link.
			link, path, anchor := match[0], strings.TrimSuffix(strings.TrimRight(match[2], ".,;:!?"), "/"), match[3]
			target := "../../" + path
			if strings.HasPrefix(match[1], "agile-lab-dev.github.io") {
				if path == "" {
					path = "index"
				}
				target = docsRoot + path + ".md"
				if _, err := os.Stat(target); err != nil {
					target += "x"
				}
			}
			linked, err := os.ReadFile(target)
			switch {
			case err != nil:
				t.Errorf("%s: %s leads nowhere", page, link)
			case anchor != "" && !slices.Contains(anchors(string(linked)), anchor):
				t.Errorf("%s: %s has no such heading", page, link)
			}
		}
	}
}

var lineComment = regexp.MustCompile(`(?m)^\s*//.*$`)

// TestDocsSidebar fails on a page that the sidebar leaves out.
func TestDocsSidebar(t *testing.T) {
	config, err := os.ReadFile("../../website/astro.config.mjs")
	if err != nil {
		t.Fatal(err)
	}
	for _, page := range docsPages(t) {
		slug, err := filepath.Rel(docsRoot, page)
		if err != nil {
			t.Fatal(err)
		}
		slug = filepath.ToSlash(strings.TrimSuffix(slug, filepath.Ext(slug)))
		if strings.HasPrefix(slug, "..") || slug == "index" {
			continue
		}
		if !strings.Contains(lineComment.ReplaceAllString(string(config), ""), "'"+slug+"'") {
			t.Errorf("astro.config.mjs: the sidebar has no %q", slug)
		}
	}
}
