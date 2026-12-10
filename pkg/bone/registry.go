package bone

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// httpClient is the shared HTTP client used by every registry/source fetch.
// Tests may swap it out (e.g. for a TLS test server's client).
var httpClient = &http.Client{Timeout: 30 * time.Second}

// secureGet performs an HTTP GET, refusing any URL that isn't https://.
// This is the single choke point all fetches in this package go through,
// so no caller can accidentally (or be tricked into) fetching over plain
// HTTP, where responses can be tampered with or intercepted in transit.
func secureGet(rawURL string) (*http.Response, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL %q: %w", rawURL, err)
	}
	if u.Scheme != "https" {
		return nil, fmt.Errorf("refusing to fetch non-https URL: %s", rawURL)
	}
	return httpClient.Get(rawURL)
}

// moduleComponentRe restricts author/name segments to characters that are
// safe to embed in filesystem paths and registry URLs. In particular it
// rejects "..", "/", and leading "." (hidden/relative segments), which
// closes the path-traversal hole described in issue #188.
var moduleComponentRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// validateModuleComponent ensures an author or module name segment cannot be
// used for path traversal (e.g. "..", "/", absolute paths).
func validateModuleComponent(kind, s string) error {
	if !moduleComponentRe.MatchString(s) {
		return fmt.Errorf("invalid module %s %q: must match %s", kind, s, moduleComponentRe.String())
	}
	return nil
}

// safeJoin joins elem onto base and guarantees the resulting path cannot
// escape base (e.g. via a module name/author containing "..").
func safeJoin(base string, elem ...string) (string, error) {
	target := filepath.Join(base, filepath.Join(elem...))
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return "", fmt.Errorf("invalid path %q: %w", target, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes base directory %q", target, base)
	}
	return target, nil
}

// ParseModuleSpec parses a module specification like "AUTHOR/name@version"
func ParseModuleSpec(spec string) (author, name, version string, err error) {
	// Split by @
	parts := strings.SplitN(spec, "@", 2)
	moduleRef := parts[0]
	if len(parts) == 2 {
		version = parts[1]
	}

	// Split author/name
	slashParts := strings.SplitN(moduleRef, "/", 2)
	if len(slashParts) != 2 {
		return "", "", "", fmt.Errorf("invalid module format: expected AUTHOR/name, got %s", moduleRef)
	}

	author = strings.ToLower(slashParts[0])
	name = strings.ToLower(slashParts[1])

	if err := validateModuleComponent("author", author); err != nil {
		return "", "", "", err
	}
	if err := validateModuleComponent("name", name); err != nil {
		return "", "", "", err
	}

	return author, name, version, nil
}

// GetIndexPath returns the Boneyard index path for a module
func GetIndexPath(author, name string) string {
	// Path: A/AU/AUTHOR/name
	prefix1 := string(author[0])
	prefix2 := author[:min(2, len(author))]
	return fmt.Sprintf("%s/%s/%s/%s", prefix1, prefix2, author, name)
}

// FetchMeta fetches meta.toml from the registry
func FetchMeta(author, name string) (*Meta, error) {
	if err := validateModuleComponent("author", author); err != nil {
		return nil, err
	}
	if err := validateModuleComponent("name", name); err != nil {
		return nil, err
	}
	indexPath := GetIndexPath(author, name)
	registryURL := GetRegistryURL()
	url := fmt.Sprintf("%s/%s/meta.toml", registryURL, indexPath)

	resp, err := secureGet(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch meta.toml: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == 404 {
		return nil, fmt.Errorf("module %s/%s not found in Boneyard", author, name)
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("failed to fetch meta.toml: HTTP %d", resp.StatusCode)
	}

	var meta Meta
	if _, err := toml.NewDecoder(resp.Body).Decode(&meta); err != nil {
		return nil, fmt.Errorf("failed to parse meta.toml: %w", err)
	}

	return &meta, nil
}

// FetchVersion fetches version info from the registry
func FetchVersion(author, name, version string) (*VersionInfo, error) {
	if err := validateModuleComponent("author", author); err != nil {
		return nil, err
	}
	if err := validateModuleComponent("name", name); err != nil {
		return nil, err
	}
	indexPath := GetIndexPath(author, name)

	var filename string
	if version == "" || version == "latest" {
		filename = "latest.toml"
	} else {
		filename = version + ".toml"
	}

	registryURL := GetRegistryURL()
	url := fmt.Sprintf("%s/%s/%s", registryURL, indexPath, filename)

	resp, err := secureGet(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch version info: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == 404 {
		if version == "" || version == "latest" {
			return nil, fmt.Errorf("module %s/%s has no releases yet", author, name)
		}
		return nil, fmt.Errorf("version %s not found for %s/%s", version, author, name)
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("failed to fetch version info: HTTP %d", resp.StatusCode)
	}

	var info VersionInfo
	if _, err := toml.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, fmt.Errorf("failed to parse version info: %w", err)
	}

	return &info, nil
}

// FetchFile fetches a file from the module's source repository
func FetchFile(sourceURL, commit, filePath string) ([]byte, error) {
	// Convert GitHub URL to raw URL
	// https://github.com/author/repo -> https://raw.githubusercontent.com/author/repo/COMMIT/file
	rawURL := strings.Replace(sourceURL, "github.com", "raw.githubusercontent.com", 1)
	url := fmt.Sprintf("%s/%s/%s", rawURL, commit, filePath)

	resp, err := secureGet(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch %s: %w", filePath, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("failed to fetch %s: HTTP %d", filePath, resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
