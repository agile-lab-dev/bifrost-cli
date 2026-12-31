package worktree

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

// CheckoutRoot is Root, or the nearest directory with a .git entry when git is
// missing or refuses the repository, such as one that another user owns. It is
// "" outside a repository.
func CheckoutRoot() string {
	if root, err := Root(); err == nil {
		return root
	}
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// MainRoot returns the top directory of the main checkout, also from a linked
// worktree of the repository.
func MainRoot() (string, error) {
	dirs, err := git("rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir")
	if err != nil {
		return "", err
	}
	if own, common, _ := strings.Cut(dirs, "\n"); own == common {
		return Root()
	}
	list, err := List()
	if err != nil || len(list) == 0 {
		return "", fmt.Errorf("find the main checkout: %w", cmp.Or(err, errors.New("git lists no worktree")))
	}
	// A submodule lists its git directory, which knows where the checkout is.
	// A bare repository, or a separate git directory, does not: there the
	// current checkout is all there is.
	if root, err := git("-C", list[0].Path, "rev-parse", "--show-toplevel"); err == nil {
		return root, nil
	}
	return Root()
}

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

// Ignored reports whether git ignores path in the main checkout, whose rules
// and files are the ones that count, wherever Bifrost runs.
func Ignored(path string) bool {
	root, err := MainRoot()
	return err == nil && gitOK("-C", root, "check-ignore", "-q", path)
}

// Exclude adds .worktrees/ to .git/info/exclude, once.
func Exclude() error {
	if Ignored(".worktrees/") {
		return nil
	}
	path, err := git("rev-parse", "--path-format=absolute", "--git-path", "info/exclude")
	if err != nil {
		return err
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

// preferredBases are the branches a new worktree forks from, the first one first.
var preferredBases = []string{"origin/main", "origin/master", "origin/develop", "origin/dev"}

// DefaultBase returns the branch a new worktree branches from: the first of
// origin/main, origin/master, origin/develop and origin/dev that exists, then
// origin's default branch, then the alphabetically first origin branch, and the
// current branch when there are no origin branches. The chosen base is never
// remembered.
func DefaultBase() string {
	if branches := originBranches(); len(branches) > 0 {
		head, _ := git("symbolic-ref", "--quiet", "refs/remotes/origin/HEAD")
		head = strings.TrimPrefix(head, "refs/remotes/")
		for _, preferred := range append(slices.Clone(preferredBases), head) {
			if slices.Contains(branches, preferred) {
				return preferred
			}
		}
		return branches[0]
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
	for _, name := range originBranches() {
		if name != def {
			out = append(out, name)
		}
	}
	return out
}

// originBranches returns origin's branches, sorted, without the symbolic
// origin/HEAD, whose short name is just "origin".
func originBranches() []string {
	refs, err := git("for-each-ref", "--format=%(if)%(symref)%(then)%(else)%(refname:short)%(end)", "refs/remotes/origin")
	if err != nil {
		return nil
	}
	return strings.Fields(refs)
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

// Remove removes the worktree at path, and keeps its branch. Git refuses the
// main checkout, a locked worktree and one with modified or untracked files.
// Ignored files go with the directory, so a worktree that holds another one,
// under an ignored .worktrees/, is refused here.
func Remove(path string) error {
	list, err := List()
	if err != nil {
		return err
	}
	for _, item := range list {
		if rel, err := filepath.Rel(resolved(path), resolved(item.Path)); err == nil && rel != "." && filepath.IsLocal(rel) {
			return fmt.Errorf("%s holds another worktree, delete it first: %s", path, item.Path)
		}
	}
	// Said outright: with showUntrackedFiles=no git deletes untracked files.
	_, err = git("-c", "status.showUntrackedFiles=normal", "worktree", "remove", "--", path)
	return err
}

// resolved is path without symlinks, or path itself when it is not there.
func resolved(path string) string {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		return target
	}
	return path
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
	main, err := MainRoot()
	if err != nil {
		return err
	}
	if resolved(main) == resolved(target) {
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

// copyEntry copies the files git ignores at one .worktreeinclude entry, a file
// or a directory, from source to target. It never copies the worktrees.
func copyEntry(source, target, entry string) error {
	if !filepath.IsLocal(entry) {
		return nil
	}
	out, err := git("-C", source, "--literal-pathspecs", "ls-files", "-z",
		"--others", "--ignored", "--exclude-standard", "--", entry)
	if err != nil {
		return err
	}
	for _, name := range strings.Split(out, "\x00") {
		if name == "" || strings.HasPrefix(name, ".worktrees/") {
			continue
		}
		// Git lists a nested repository as one directory, hence the walk.
		err := filepath.WalkDir(filepath.Join(source, name), func(path string, item os.DirEntry, err error) error {
			if err != nil || item.IsDir() {
				return err
			}
			rel, err := filepath.Rel(source, path)
			if err != nil {
				return err
			}
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			return copyFile(path, filepath.Join(target, rel), info)
		})
		if err != nil {
			return err
		}
	}
	return nil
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

// Path is where a new worktree named name goes: under .worktrees/ in the main
// checkout, with the branch's slashes turned into dashes.
func Path(name string) (string, error) {
	root, err := MainRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, ".worktrees", strings.ReplaceAll(name, "/", "-")), nil
}
