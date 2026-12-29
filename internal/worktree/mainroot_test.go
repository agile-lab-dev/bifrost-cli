package worktree

import (
	"os"
	"path/filepath"
	"testing"
)

func wantPath(t *testing.T, dir, name, root string) {
	t.Helper()
	inDir(t, dir, func() {
		got, err := Path(name)
		if err != nil {
			t.Fatal(err)
		}
		// Compared as files: git and Go can spell one directory differently.
		parent := filepath.Dir(got)
		gotRoot, gotErr := os.Stat(filepath.Dir(parent))
		wantRoot, wantErr := os.Stat(root)
		if gotErr != nil || wantErr != nil || !os.SameFile(gotRoot, wantRoot) ||
			filepath.Base(parent) != ".worktrees" || filepath.Base(got) != name {
			t.Errorf("from %s: Path = %s, want %s under %s", dir, got, name, root)
		}
	})
}

// TestCreateFromALinkedWorktree checks a new worktree goes under the main
// checkout, and is excluded from git, wherever Bifrost runs.
func TestCreateFromALinkedWorktree(t *testing.T) {
	r := newRepo(t)
	linked := filepath.Join(r.root, "linked")
	r.git("worktree", "add", "-b", "linked", linked, "main")
	wantPath(t, r.path, "x", r.path)
	wantPath(t, linked, "x", r.path)
	inDir(t, linked, func() {
		path, err := NewFlow().Create("x", "main")
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Base(filepath.Dir(filepath.Dir(path))) != filepath.Base(r.path) {
			t.Errorf("created at %s, want under the main checkout", path)
		}
	})
	if status := r.git("status", "--porcelain"); status != "" {
		t.Errorf("the main checkout sees %q, want .worktrees/ excluded", status)
	}
}

// TestPathInASubmodule checks a submodule's worktrees go under the submodule,
// not under the git directory git lists as its main worktree.
func TestPathInASubmodule(t *testing.T) {
	source := newRepo(t)
	r := newRepo(t)
	r.git("-c", "protocol.file.allow=always", "submodule", "add", source.path, "sub")
	sub := filepath.Join(r.path, "sub")
	linked := filepath.Join(r.root, "linked")
	r.git("-C", sub, "worktree", "add", "-b", "linked", linked)
	wantPath(t, sub, "x", sub)
	wantPath(t, linked, "x", sub)
}

// TestCreateAsksTheMainCheckoutWhatIsIgnored checks the rules of the linked
// worktree Bifrost runs in do not stand in for those of the main checkout.
func TestCreateAsksTheMainCheckoutWhatIsIgnored(t *testing.T) {
	r := newRepo(t)
	r.write(".worktreeinclude", ".env\n")
	r.write(".gitignore", "/.env\n")
	r.git("add", ".worktreeinclude", ".gitignore")
	r.git("commit", "-m", "include")
	r.write(".env", "SECRET=1\n")
	linked := filepath.Join(r.root, "linked")
	r.git("worktree", "add", "-b", "linked", linked)
	// This branch ignores .worktrees/ and not .env; main does the reverse.
	if err := os.WriteFile(filepath.Join(linked, ".gitignore"), []byte(".worktrees/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	inDir(t, linked, func() {
		path, err := NewFlow().Create("x", "main")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(path, ".env")); err != nil {
			t.Errorf(".env was not copied: %v", err)
		}
	})
	if status := r.git("status", "--porcelain"); status != "" {
		t.Errorf("the main checkout sees %q", status)
	}
}

// TestPathWithoutAMainCheckout checks a bare repository, which has none, keeps
// its worktrees under the one Bifrost runs in.
func TestPathWithoutAMainCheckout(t *testing.T) {
	r := newRepo(t)
	bare := filepath.Join(r.root, "bare.git")
	linked := filepath.Join(r.root, "linked")
	r.git("clone", "--bare", r.path, bare)
	r.git("-C", bare, "worktree", "add", linked, "main")
	wantPath(t, linked, "x", linked)
}
