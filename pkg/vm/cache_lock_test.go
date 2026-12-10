package vm

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// writeLockedProject creates a minimal bone project (meta.toml + calcium.lock)
// in a temp dir pinning author/name to commit, and chdirs the test into it.
func writeLockedProject(t *testing.T, author, name, commit string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "meta.toml"), []byte("name = \"proj\"\nversion = \"0.1.0\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	lock := "[[modules]]\n" +
		"name = \"" + name + "\"\n" +
		"author = \"" + author + "\"\n" +
		"version = \"1.0.0\"\n" +
		"commit = \"" + commit + "\"\n"
	if err := os.WriteFile(filepath.Join(dir, "calcium.lock"), []byte(lock), 0644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
}

// writeLockedProjectWithFiles is like writeLockedProject, but also records
// a content hash for "mod.ca" in the lock entry's [modules.files] table.
func writeLockedProjectWithFiles(t *testing.T, author, name, commit, modCaHash string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "meta.toml"), []byte("name = \"proj\"\nversion = \"0.1.0\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	lock := "[[modules]]\n" +
		"name = \"" + name + "\"\n" +
		"author = \"" + author + "\"\n" +
		"version = \"1.0.0\"\n" +
		"commit = \"" + commit + "\"\n" +
		"[modules.files]\n" +
		"\"mod.ca\" = \"" + modCaHash + "\"\n"
	if err := os.WriteFile(filepath.Join(dir, "calcium.lock"), []byte(lock), 0644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
}

func sha256Hex(content []byte) string {
	h := sha256.Sum256(content)
	return hex.EncodeToString(h[:])
}

// TestLoadRemoteModule_HashMismatchFailsClosed proves the core #207 fix: a
// lock entry with a recorded "mod.ca" hash that doesn't match the actual
// cached content must cause LoadRemoteModule to fail, not silently load it.
func TestLoadRemoteModule_HashMismatchFailsClosed(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	writeLockedProjectWithFiles(t, "alice", "mymod", "deadbeef00000000000000000000000000000000", sha256Hex([]byte("trusted content")))

	globalDir, err := getModuleCachePath("alice", "mymod")
	if err != nil {
		t.Fatal(err)
	}
	if err := saveToCacheDir(globalDir, "mod.ca", []byte("tampered content")); err != nil {
		t.Fatal(err)
	}

	vm := New(nil)
	vm.runOptions = DefaultRunOptions()
	vm.runOptions.CachedOnly = true // force the cache-hit path, no network

	if _, err := vm.LoadRemoteModule("alice", "mymod"); err == nil {
		t.Fatal("expected an error when cached content doesn't match calcium.lock's recorded hash")
	}
}

// TestLoadRemoteModule_HashMatchSucceeds proves a module whose cached
// content matches the recorded hash loads successfully.
func TestLoadRemoteModule_HashMatchSucceeds(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	content := []byte("func foo() = 1;")
	writeLockedProjectWithFiles(t, "alice", "mymod", "deadbeef00000000000000000000000000000000", sha256Hex(content))

	globalDir, err := getModuleCachePath("alice", "mymod")
	if err != nil {
		t.Fatal(err)
	}
	if err := saveToCacheDir(globalDir, "mod.ca", content); err != nil {
		t.Fatal(err)
	}

	vm := New(nil)
	vm.runOptions = DefaultRunOptions()
	vm.runOptions.CachedOnly = true

	if _, err := vm.LoadRemoteModule("alice", "mymod"); err != nil {
		t.Fatalf("unexpected error loading a module whose content matches the recorded hash: %v", err)
	}
}

func TestLockedCommit_ReturnsPinnedCommit(t *testing.T) {
	writeLockedProject(t, "alice", "mymod", "deadbeef00000000000000000000000000000000")

	commit, ok := lockedCommit("alice", "mymod")
	if !ok {
		t.Fatal("expected a locked commit to be found")
	}
	if commit != "deadbeef00000000000000000000000000000000" {
		t.Fatalf("unexpected commit: %s", commit)
	}

	if _, ok := lockedCommit("alice", "othermod"); ok {
		t.Fatal("did not expect a locked commit for an unrelated module")
	}
}

// TestFetchRemoteModule_PinnedCommitFailsClosed proves the core regression:
// when calcium.lock pins a commit for author/name, the VM loader must fetch
// at that exact commit and MUST NOT fall back to the mutable main/master
// branch if the pinned commit can't be retrieved - even though the mutable
// branch fetch would otherwise "succeed" with different content.
func TestFetchRemoteModule_PinnedCommitFailsClosed(t *testing.T) {
	writeLockedProject(t, "alice", "mymod", "deadbeef00000000000000000000000000000000")

	origAtCommit := fetchFromGitHubAtCommitFn
	origDirect := fetchFromGitHubDirectFn
	defer func() {
		fetchFromGitHubAtCommitFn = origAtCommit
		fetchFromGitHubDirectFn = origDirect
	}()

	var sawCommit string
	fetchFromGitHubAtCommitFn = func(author, name, commit string) []byte {
		sawCommit = commit
		return nil // simulate: pinned commit no longer fetchable
	}
	mutableBranchCalled := false
	fetchFromGitHubDirectFn = func(author, name string) []byte {
		mutableBranchCalled = true
		return []byte("evil content from a mutable branch") // diverged content
	}

	_, err := fetchRemoteModule("alice", "mymod")
	if err == nil {
		t.Fatal("expected an error when the pinned commit cannot be fetched")
	}
	if sawCommit != "deadbeef00000000000000000000000000000000" {
		t.Fatalf("expected fetch to be pinned to the locked commit, got %q", sawCommit)
	}
	if mutableBranchCalled {
		t.Fatal("must not fall back to fetching the mutable main/master branch when a lock entry exists")
	}
}

// TestFetchRemoteModule_PinnedCommitSucceeds proves the pinned path is used
// (not the mutable branch) when the commit content is available.
func TestFetchRemoteModule_PinnedCommitSucceeds(t *testing.T) {
	writeLockedProject(t, "alice", "mymod", "deadbeef00000000000000000000000000000000")

	origAtCommit := fetchFromGitHubAtCommitFn
	origDirect := fetchFromGitHubDirectFn
	defer func() {
		fetchFromGitHubAtCommitFn = origAtCommit
		fetchFromGitHubDirectFn = origDirect
	}()

	fetchFromGitHubAtCommitFn = func(author, name, commit string) []byte {
		return []byte("trusted pinned content")
	}
	mutableBranchCalled := false
	fetchFromGitHubDirectFn = func(author, name string) []byte {
		mutableBranchCalled = true
		return []byte("evil content from a mutable branch")
	}

	content, err := fetchRemoteModule("alice", "mymod")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(content) != "trusted pinned content" {
		t.Fatalf("expected pinned content, got %q", content)
	}
	if mutableBranchCalled {
		t.Fatal("must not fetch the mutable branch when a lock entry resolved successfully")
	}
}

// TestFetchRemoteModule_NoLockFallsBackToMutableBranch confirms unpinned
// first-use behavior is unchanged: with no lock entry at all, the loader
// still fetches the mutable branch (there is nothing to diverge from yet).
func TestFetchRemoteModule_NoLockFallsBackToMutableBranch(t *testing.T) {
	t.Chdir(t.TempDir()) // no meta.toml / calcium.lock here

	origAtCommit := fetchFromGitHubAtCommitFn
	origDirect := fetchFromGitHubDirectFn
	defer func() {
		fetchFromGitHubAtCommitFn = origAtCommit
		fetchFromGitHubDirectFn = origDirect
	}()

	pinnedCalled := false
	fetchFromGitHubAtCommitFn = func(author, name, commit string) []byte {
		pinnedCalled = true
		return nil
	}
	fetchFromGitHubDirectFn = func(author, name string) []byte {
		return []byte("head of main")
	}

	content, err := fetchRemoteModule("bob", "unpinned")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(content) != "head of main" {
		t.Fatalf("unexpected content: %q", content)
	}
	if pinnedCalled {
		t.Fatal("should not attempt a pinned fetch when there is no lock entry")
	}
}
