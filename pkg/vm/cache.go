package vm

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ytnobody/calcium-lang/pkg/bone"
)

// moduleComponentRe restricts author/name (and GitHub author/repo) path
// segments to characters safe for filesystem paths, rejecting "..", "/",
// and other path-traversal payloads (issue #188).
var moduleComponentRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

func validateModuleComponent(s string) error {
	if !moduleComponentRe.MatchString(s) {
		return fmt.Errorf("invalid module path component %q", s)
	}
	return nil
}

// getCacheDir returns the path to the module cache directory
func getCacheDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		// Fallback to current directory
		return filepath.Join(".", ".calcium", "cache")
	}
	return filepath.Join(home, ".calcium", "cache")
}

// getModuleCachePath returns the path to a specific module's cache directory.
// It rejects author/name values that could escape the cache directory
// (e.g. containing "..") to prevent path traversal (issue #188).
func getModuleCachePath(author, name string) (string, error) {
	if err := validateModuleComponent(author); err != nil {
		return "", err
	}
	if err := validateModuleComponent(name); err != nil {
		return "", err
	}
	return filepath.Join(getCacheDir(), author, name), nil
}

// ensureCacheDir creates the cache directory for a module if it doesn't exist
func ensureCacheDir(author, name string) error {
	path, err := getModuleCachePath(author, name)
	if err != nil {
		return err
	}
	return os.MkdirAll(path, 0755)
}

// readCachedModule reads a module from the cache directory
// Returns the content if found, nil otherwise
func readCachedModule(cacheDir string) []byte {
	modPath := filepath.Join(cacheDir, "mod.ca")
	content, err := os.ReadFile(modPath)
	if err != nil {
		return nil
	}
	return content
}

// saveToCacheDir saves a module file to the cache directory
func saveToCacheDir(cacheDir, filename string, content []byte) error {
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(cacheDir, filename), content, 0644)
}

// httpGet performs an HTTP GET request and returns the response body
// Returns nil on any error
func httpGet(url string) []byte {
	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	resp, err := client.Get(url)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	return body
}

// fetchFromGitHubDirect attempts to fetch a module directly from GitHub
// It tries the following URL patterns in order:
// 1. github.com/{author}/{name}-calcium/main/mod.ca (suffix convention)
// 2. github.com/{author}/{name}/main/mod.ca (direct name)
// 3. github.com/{author}/{name}-calcium/master/mod.ca (fallback branch)
// 4. github.com/{author}/{name}/master/mod.ca (fallback branch)
func fetchFromGitHubDirect(author, name string) []byte {
	// Try main branch first with -calcium suffix
	url := "https://raw.githubusercontent.com/" + author + "/" + name + "-calcium/main/mod.ca"
	if content := httpGet(url); content != nil {
		return content
	}

	// Try main branch without suffix
	url = "https://raw.githubusercontent.com/" + author + "/" + name + "/main/mod.ca"
	if content := httpGet(url); content != nil {
		return content
	}

	// Try master branch with -calcium suffix (fallback)
	url = "https://raw.githubusercontent.com/" + author + "/" + name + "-calcium/master/mod.ca"
	if content := httpGet(url); content != nil {
		return content
	}

	// Try master branch without suffix (fallback)
	url = "https://raw.githubusercontent.com/" + author + "/" + name + "/master/mod.ca"
	return httpGet(url)
}

// fetchRawGitHub fetches a file from GitHub's raw content URL
func fetchRawGitHub(author, repo, branch, file string) []byte {
	url := "https://raw.githubusercontent.com/" + author + "/" + repo + "/" + branch + "/" + file
	return httpGet(url)
}

// lockedCommit looks up calcium.lock (relative to the current working
// directory, same as the rest of the bone tooling) for a pinned commit for
// author/name. It returns ok=false if there is no project, no lock file, or
// no matching entry.
func lockedCommit(author, name string) (commit string, ok bool) {
	projectRoot, err := bone.FindProjectRoot()
	if err != nil || projectRoot == "" {
		return "", false
	}
	lock, err := bone.LoadLockFile(projectRoot)
	if err != nil {
		return "", false
	}
	for _, m := range lock.Modules {
		if m.Author == author && m.Name == name && m.Commit != "" {
			return m.Commit, true
		}
	}
	return "", false
}

// lockedFiles looks up calcium.lock (same project resolution as lockedCommit)
// for the content-hash map recorded for author/name by `bone add`. It
// returns ok=false if there is no project, no lock file, or no matching
// entry with hashes recorded (e.g. an older lock written before #207).
func lockedFiles(author, name string) (files map[string]string, ok bool) {
	projectRoot, err := bone.FindProjectRoot()
	if err != nil || projectRoot == "" {
		return nil, false
	}
	lock, err := bone.LoadLockFile(projectRoot)
	if err != nil {
		return nil, false
	}
	for _, m := range lock.Modules {
		if m.Author == author && m.Name == name && len(m.Files) > 0 {
			return m.Files, true
		}
	}
	return nil, false
}

// verifyLockedContent checks content against the "mod.ca" hash recorded in
// calcium.lock for author/name, if any. It fails closed: when a lock entry
// records a hash, content that doesn't match it is refused, whether that
// content came from a fresh fetch or from a local/global cache hit. When
// there is no lock entry (or no recorded hash), it is a no-op - that case is
// first-use trust, handled by fetchRemoteModule's caller.
func verifyLockedContent(author, name string, content []byte) error {
	files, ok := lockedFiles(author, name)
	if !ok {
		return nil
	}
	expected, ok := files["mod.ca"]
	if !ok {
		return nil
	}
	if !VerifyFileHash(content, expected) {
		return fmt.Errorf("module %s/%s content does not match the hash recorded in calcium.lock; refusing to load (possible tampering or a corrupted cache)", author, name)
	}
	return nil
}

// fetchFromGitHubAtCommit fetches a module pinned to an exact commit SHA,
// trying the same repo-name conventions as fetchFromGitHubDirect. Unlike
// fetching "main"/"master", a commit SHA is immutable, so this cannot be
// silently swapped out from under a previously-resolved module.
func fetchFromGitHubAtCommit(author, name, commit string) []byte {
	url := "https://raw.githubusercontent.com/" + author + "/" + name + "-calcium/" + commit + "/mod.ca"
	if content := httpGet(url); content != nil {
		return content
	}
	url = "https://raw.githubusercontent.com/" + author + "/" + name + "/" + commit + "/mod.ca"
	return httpGet(url)
}

// Overridable seams for tests, so the pin-vs-fallback decision in
// fetchRemoteModule can be verified without hitting the real network.
var (
	fetchFromGitHubAtCommitFn = fetchFromGitHubAtCommit
	fetchFromGitHubDirectFn   = fetchFromGitHubDirect
)

// fetchRemoteModule resolves the content for a remote "author/name" module.
// If calcium.lock pins a commit for this module (written by `bone add`), the
// fetch is pinned to that exact commit and fails closed rather than silently
// falling back to the mutable main/master branch. Only when there is no lock
// entry at all does it fetch the mutable branch HEAD (first-use trust).
func fetchRemoteModule(author, name string) ([]byte, error) {
	if commit, ok := lockedCommit(author, name); ok {
		content := fetchFromGitHubAtCommitFn(author, name, commit)
		if content == nil {
			return nil, fmt.Errorf("module %s/%s is pinned to commit %s in calcium.lock, but that commit could not be fetched; refusing to fall back to the mutable main/master branch", author, name, commit)
		}
		return content, nil
	}
	content := fetchFromGitHubDirectFn(author, name)
	if content == nil {
		return nil, fmt.Errorf("remote module not found: %s/%s", author, name)
	}
	return content, nil
}

// parseGitHubURL parses a GitHub URL and returns author and repo
// Input: "github.com/ytnobody/json-calcium"
// Output: "ytnobody", "json-calcium"
func parseGitHubURL(url string) (author, repo string) {
	// Remove protocol prefix if present
	url = strings.TrimPrefix(url, "https://")
	url = strings.TrimPrefix(url, "http://")

	// Split by /
	parts := strings.Split(url, "/")
	if len(parts) >= 3 {
		// parts[0] = "github.com"
		// parts[1] = author
		// parts[2] = repo
		return parts[1], parts[2]
	}
	return "", ""
}

// ============================================================
// Exported functions for calcium cache command
// ============================================================

// GetCacheDir returns the path to the module cache directory
func GetCacheDir() string {
	return getCacheDir()
}

// CachedModule represents information about a cached module
type CachedModule struct {
	Author  string
	Name    string
	Path    string
	Size    int64
	ModTime time.Time
}

// ListCachedModules returns a list of all cached modules
func ListCachedModules() ([]CachedModule, error) {
	cacheDir := getCacheDir()
	var modules []CachedModule

	// Check if cache directory exists
	if _, err := os.Stat(cacheDir); os.IsNotExist(err) {
		return modules, nil // Empty list if no cache
	}

	// Walk through cache directory
	err := filepath.WalkDir(cacheDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		// Look for mod.ca files
		if !d.IsDir() && d.Name() == "mod.ca" {
			info, err := d.Info()
			if err != nil {
				return nil // Skip this file
			}

			// Extract author/name from path
			rel, err := filepath.Rel(cacheDir, path)
			if err != nil {
				return nil
			}
			parts := strings.Split(filepath.Dir(rel), string(filepath.Separator))
			if len(parts) >= 2 {
				modules = append(modules, CachedModule{
					Author:  parts[0],
					Name:    parts[1],
					Path:    filepath.Dir(path),
					Size:    info.Size(),
					ModTime: info.ModTime(),
				})
			}
		}
		return nil
	})

	return modules, err
}

// GetCacheSize returns the total size of the cache directory in bytes
func GetCacheSize() (int64, error) {
	cacheDir := getCacheDir()
	var totalSize int64

	if _, err := os.Stat(cacheDir); os.IsNotExist(err) {
		return 0, nil
	}

	err := filepath.WalkDir(cacheDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			info, err := d.Info()
			if err == nil {
				totalSize += info.Size()
			}
		}
		return nil
	})

	return totalSize, err
}

// ClearCache removes all cached modules
func ClearCache() error {
	cacheDir := getCacheDir()
	if _, err := os.Stat(cacheDir); os.IsNotExist(err) {
		return nil // Nothing to clear
	}
	return os.RemoveAll(cacheDir)
}

// FetchAndCacheModule fetches a remote module and caches it
// Returns the cached content and any error
func FetchAndCacheModule(author, name string) ([]byte, error) {
	cacheDir, err := getModuleCachePath(author, name)
	if err != nil {
		return nil, err
	}

	content := fetchFromGitHubDirect(author, name)
	if content == nil {
		return nil, fmt.Errorf("module not found: %s/%s", author, name)
	}

	// Save to cache
	if err := saveToCacheDir(cacheDir, "mod.ca", content); err != nil {
		return content, fmt.Errorf("failed to cache module: %w", err)
	}

	return content, nil
}

// FetchAndCacheGitHubURL fetches a module from a GitHub URL and caches it
func FetchAndCacheGitHubURL(url string) ([]byte, error) {
	author, repo := parseGitHubURL(url)
	if author == "" || repo == "" {
		return nil, fmt.Errorf("invalid GitHub URL: %s", url)
	}
	cacheDir, err := getModuleCachePath(author, repo)
	if err != nil {
		return nil, err
	}

	// Try main branch first, then master
	content := fetchRawGitHub(author, repo, "main", "mod.ca")
	if content == nil {
		content = fetchRawGitHub(author, repo, "master", "mod.ca")
	}
	if content == nil {
		return nil, fmt.Errorf("module not found: %s", url)
	}

	// Save to cache
	if err := saveToCacheDir(cacheDir, "mod.ca", content); err != nil {
		return content, fmt.Errorf("failed to cache module: %w", err)
	}

	return content, nil
}

// IsModuleCached checks if a module is already cached
func IsModuleCached(author, name string) bool {
	cacheDir, err := getModuleCachePath(author, name)
	if err != nil {
		return false
	}
	return readCachedModule(cacheDir) != nil
}
