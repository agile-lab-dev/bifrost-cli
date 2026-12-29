package worktree

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// git runs git in the current directory and returns its standard output. A
// non-zero exit, or no git on PATH, is an error that carries the command's
// error output.
func git(args ...string) (string, error) {
	cmd := exec.CommandContext(context.Background(), "git", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), message)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// gitOK reports whether git succeeds. A failure is an answer, not an error.
func gitOK(args ...string) bool {
	_, err := git(args...)
	return err == nil
}

// Root returns the top directory of the repository, or an error outside one.
func Root() (string, error) { return git("rev-parse", "--show-toplevel") }

// IsValidRefName reports whether name can be a branch name: git accepts
// refs/heads/name, and it is not empty, HEAD or a name git would rewrite.
func IsValidRefName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || name == "HEAD" {
		return false
	}
	return gitOK("check-ref-format", "refs/heads/"+name)
}

// worktreeAt returns the worktree of list at path, if there is one.
func worktreeAt(list []Worktree, path string) (Worktree, bool, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return Worktree{}, false, err
	}
	for _, item := range list {
		itemAbs, err := filepath.EvalSymlinks(item.Path)
		if err != nil {
			itemAbs = item.Path
		}
		if itemAbs == abs || item.Path == abs {
			return item, true, nil
		}
	}
	return Worktree{}, false, nil
}

// Known reports whether name is already a branch, here or on origin, so a
// worktree of it needs no base. A name git does not accept is ErrInvalidName.
func Known(name string) (bool, error) {
	if err := checkName(name); err != nil {
		return false, err
	}
	return hasBranch(name), nil
}

// checkName refuses a name no new worktree can have: one git does not accept,
// or a remote ref such as origin/main, which would become a local branch of
// that name.
func checkName(name string) error {
	if !IsValidRefName(name) {
		return fmt.Errorf("%q: %w", name, ErrInvalidName)
	}
	if !BranchExists(name) && RemoteRefExists(name) {
		_, branch, _ := strings.Cut(name, "/")
		return fmt.Errorf("%q is a remote ref, type %q: %w", name, branch, ErrInvalidName)
	}
	return nil
}

// hasBranch reports whether name is a local branch, or one of origin's.
func hasBranch(name string) bool {
	return BranchExists(name) || RemoteRefExists("origin/"+name)
}

// BranchExists reports whether the repository has a local branch named name.
func BranchExists(name string) bool {
	return gitOK("show-ref", "--verify", "--quiet", "refs/heads/"+name)
}

// RemoteRefExists reports whether the repository has a remote-tracking ref,
// such as origin/main.
func RemoteRefExists(ref string) bool {
	return gitOK("show-ref", "--verify", "--quiet", "refs/remotes/"+ref)
}

// Ignored reports whether path is ignored by git.
func Ignored(path string) bool {
	return gitOK("check-ignore", "-q", path)
}

// Exclude adds .worktrees/ to .git/info/exclude, once.
func Exclude() error {
	root, err := Root()
	if err != nil {
		return err
	}
	path := filepath.Join(root, ".git", "info", "exclude")
	if Ignored(".worktrees/") {
		return nil
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("add .worktrees/ to .git/info/exclude: %w", err)
	}
	defer func() { _ = file.Close() }()
	if _, err := file.WriteString("\n.worktrees/\n"); err != nil {
		return fmt.Errorf("add .worktrees/ to .git/info/exclude: %w", err)
	}
	return nil
}

// DefaultBase returns the branch a new worktree branches from: the first of
// origin/main, origin/master, origin/develop and origin/dev that exists, then
// the alphabetically first origin branch, and the current branch when there
// are no origin branches. The chosen base is never remembered.
func DefaultBase() string {
	if refs, err := git("for-each-ref", "--format=%(refname:short)", "refs/remotes/origin"); err == nil {
		branches := strings.Fields(refs)
		for _, preferred := range []string{"origin/main", "origin/master", "origin/develop", "origin/dev"} {
			for _, branch := range branches {
				if branch == preferred {
					return branch
				}
			}
		}
		if len(branches) > 0 {
			return branches[0] // for-each-ref sorts them
		}
	}
	if current, err := git("rev-parse", "--abbrev-ref", "HEAD"); err == nil && current != "HEAD" {
		return current
	}
	return ""
}

// Bases returns the branches a new worktree can branch from: the default
// first, then the local branches and the origin branches, in git's order.
func Bases() []string {
	var out []string
	def := DefaultBase()
	if def != "" {
		out = append(out, def)
	}
	if refs, err := git("for-each-ref", "--format=%(refname:short)", "refs/heads"); err == nil {
		for _, name := range strings.Fields(refs) {
			if name != def {
				out = append(out, name)
			}
		}
	}
	if refs, err := git("for-each-ref", "--format=%(refname:short)", "refs/remotes/origin"); err == nil {
		for _, name := range strings.Fields(refs) {
			if name != def && name != "origin/HEAD" {
				out = append(out, name)
			}
		}
	}
	return out
}

// LocalBase is the base to preselect when its remote ref cannot be fetched:
// the local branch name without origin/, or the current branch when there is
// no such local branch.
func LocalBase(base string) string {
	name := strings.TrimPrefix(base, "origin/")
	if name != "" && BranchExists(name) {
		return name
	}
	if current, err := git("rev-parse", "--abbrev-ref", "HEAD"); err == nil && current != "HEAD" {
		return current
	}
	return name
}

// Fetch fetches branch from origin. branch is a remote-tracking name like
// origin/main, or a local branch name.
func Fetch(branch string) error {
	_, err := git("fetch", "origin", strings.TrimPrefix(branch, "origin/"))
	return err
}

// CreateWorktree adds a worktree at path on a new branch named name, forked
// from base. A worktree of an existing branch is ReuseWorktree instead.
func CreateWorktree(name, path, base string) error {
	if BranchExists(name) {
		return fmt.Errorf("a branch named %q already exists", name)
	}
	if _, err := git("worktree", "add", "--no-track", "-b", name, path, base); err != nil {
		return err
	}
	return nil
}

// ReuseWorktree adds a worktree at path that checks out the existing branch
// name. A branch only origin has gets a local branch tracking it. Git refuses when another worktree already
// has the branch checked out, and the error says so.
func ReuseWorktree(name, path string) error {
	args := []string{"worktree", "add", path, name}
	if !BranchExists(name) && RemoteRefExists("origin/"+name) {
		// Said outright: git does not guess when two remotes have the branch.
		args = []string{"worktree", "add", "--track", "-b", name, path, "origin/" + name}
	}
	if _, err := git(args...); err != nil {
		return err
	}
	return nil
}

// Worktree is one entry of git worktree list.
type Worktree struct {
	Path   string
	Branch string
}

// List returns every worktree git knows, wherever it is.
func List() ([]Worktree, error) {
	out, err := git("worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var list []Worktree
	var item Worktree
	flush := func() {
		if item.Path != "" {
			list = append(list, item)
		}
		item = Worktree{}
	}
	for scanner := bufio.NewScanner(strings.NewReader(out)); scanner.Scan(); {
		line := scanner.Text()
		switch {
		case line == "":
			flush()
		case strings.HasPrefix(line, "worktree "):
			item.Path = strings.TrimPrefix(line, "worktree ")
		case strings.HasPrefix(line, "branch "):
			item.Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		}
	}
	flush()
	return list, nil
}

// CopyIncluded copies the files listed in target's .worktreeinclude from the
// main checkout into target, which is the worktree. Only files git ignores
// are copied: a tracked file is already in the worktree. A failure leaves the
// worktree as it is.
func CopyIncluded(target string) error {
	body, err := os.ReadFile(filepath.Join(target, ".worktreeinclude"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read .worktreeinclude: %w", err)
	}
	common, err := git("rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	main, err := filepath.EvalSymlinks(filepath.Join(filepath.Dir(common), "."))
	if err != nil {
		return err
	}
	if same, err := filepath.EvalSymlinks(target); err == nil {
		target = same
	}
	if main == target {
		return nil // the main checkout has nothing to copy from
	}
	for _, entry := range strings.Split(string(body), "\n") {
		entry = strings.TrimSpace(entry)
		if entry == "" || strings.HasPrefix(entry, "#") {
			continue
		}
		if err := copyEntry(main, target, entry); err != nil {
			return err
		}
	}
	return nil
}

// copyEntry copies one .worktreeinclude entry from source to target.
func copyEntry(source, target, entry string) error {
	from := filepath.Join(source, entry)
	to := filepath.Join(target, entry)
	info, err := os.Stat(from)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !Ignored(entry) {
		return nil
	}
	if info.IsDir() {
		return filepath.WalkDir(from, func(path string, item os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(source, path)
			if err != nil {
				return err
			}
			if item.IsDir() || !Ignored(rel) {
				return nil
			}
			info, err := item.Info()
			if err != nil {
				return err
			}
			return copyFile(path, filepath.Join(target, rel), info)
		})
	}
	return copyFile(from, to, info)
}

// copyFile copies one file, making the parent directories.
func copyFile(from, to string, info os.FileInfo) error {
	body, err := os.ReadFile(from)
	if err != nil {
		return fmt.Errorf("copy %s: %w", from, err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return fmt.Errorf("copy %s: %w", from, err)
	}
	if err := os.WriteFile(to, body, info.Mode().Perm()); err != nil {
		return fmt.Errorf("copy %s: %w", from, err)
	}
	return nil
}

// Path is where a new worktree named name goes: under .worktrees/ in the
// repository, with the branch's slashes turned into dashes.
func Path(name string) (string, error) {
	root, err := Root()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, ".worktrees", strings.ReplaceAll(name, "/", "-")), nil
}
