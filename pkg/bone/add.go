package bone

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// getGlobalCacheDir returns the global module cache directory (~/.calcium/cache)
func getGlobalCacheDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".calcium", "cache")
	}
	return filepath.Join(home, ".calcium", "cache")
}

// Add adds a module from Boneyard
// If global is true, installs to ~/.calcium/cache/
// If global is false (default), installs to ./calcium_modules/
func Add(moduleSpec string, global bool) error {
	// Parse module specification
	author, name, version, err := ParseModuleSpec(moduleSpec)
	if err != nil {
		return err
	}

	fmt.Printf("Resolving %s/%s", author, name)
	if version != "" {
		fmt.Printf("@%s", version)
	}
	if global {
		fmt.Print(" (global)")
	}
	fmt.Println("...")

	// Find project root (only required for local install)
	projectRoot, err := FindProjectRoot()
	if err != nil {
		return err
	}
	if projectRoot == "" && !global {
		return fmt.Errorf("no meta.toml found. Run 'bone init' first, or use --global")
	}

	// Load existing lock file (for local installs)
	var lock *LockFile
	if !global && projectRoot != "" {
		lock, err = LoadLockFile(projectRoot)
		if err != nil {
			return fmt.Errorf("failed to load lock file: %w", err)
		}
	} else {
		lock = &LockFile{Modules: []LockedModule{}}
	}

	// Track installed modules to avoid duplicates
	installed := make(map[string]bool)
	for _, m := range lock.Modules {
		installed[m.Author+"/"+m.Name] = true
	}

	// Install module and its dependencies
	if err := installModuleRecursive(projectRoot, author, name, version, lock, installed, 0, global, nil); err != nil {
		return err
	}

	// Save updated lock file (only for local installs)
	if !global && projectRoot != "" {
		if err := SaveLockFile(projectRoot, lock); err != nil {
			return fmt.Errorf("failed to save lock file: %w", err)
		}
	}

	return nil
}

// maxDependencyDepth bounds the dependency resolution recursion so a
// maliciously long (or cyclic) chain in a remote meta.toml can't blow the stack.
const maxDependencyDepth = 32

// installModuleRecursive installs a module and its dependencies recursively.
// path holds the chain of module keys currently being resolved (root first),
// used to detect cycles before they recurse back into an in-progress module.
func installModuleRecursive(projectRoot, author, name, version string, lock *LockFile, installed map[string]bool, depth int, global bool, path []string) error {
	moduleKey := author + "/" + name
	indent := strings.Repeat("  ", depth)

	if depth > maxDependencyDepth {
		return fmt.Errorf("dependency chain too deep (> %d): %s", maxDependencyDepth, strings.Join(append(path, moduleKey), " -> "))
	}
	for _, p := range path {
		if p == moduleKey {
			return fmt.Errorf("circular dependency detected: %s", strings.Join(append(path, moduleKey), " -> "))
		}
	}

	// Skip if already installed
	if installed[moduleKey] {
		fmt.Printf("%s- %s/%s (already installed)\n", indent, author, name)
		return nil
	}

	// Fetch module metadata from Boneyard
	meta, err := FetchMeta(author, name)
	if err != nil {
		return err
	}

	// Fetch version info
	versionInfo, err := FetchVersion(author, name, version)
	if err != nil {
		return err
	}

	resolvedVersion := versionInfo.Version
	if resolvedVersion == "" || resolvedVersion == "null" {
		resolvedVersion = versionInfo.Commit[:min(8, len(versionInfo.Commit))]
	}

	fmt.Printf("%sInstalling %s/%s@%s...\n", indent, author, name, resolvedVersion)

	// Determine install directory
	var installDir string
	var dirErr error
	if global {
		// Global: ~/.calcium/cache/author/name
		installDir, dirErr = safeJoin(getGlobalCacheDir(), author, name)
	} else {
		// Local: projectRoot/calcium_modules/author/name
		installDir, dirErr = safeJoin(projectRoot, ModulesDir, author, name)
	}
	if dirErr != nil {
		return fmt.Errorf("refusing to install %s/%s: %w", author, name, dirErr)
	}

	if err := os.MkdirAll(installDir, 0755); err != nil {
		return fmt.Errorf("failed to create install directory: %w", err)
	}

	// Fetch entry file
	entry := meta.Entry
	if entry == "" {
		entry = "mod.ca"
	}

	content, err := FetchFile(meta.SourceURL, versionInfo.Commit, entry)
	if err != nil {
		return err
	}

	// Save entry file (always as mod.ca for consistency)
	entryPath := filepath.Join(installDir, "mod.ca")
	if err := os.WriteFile(entryPath, content, 0644); err != nil {
		return fmt.Errorf("failed to write %s: %w", entry, err)
	}

	// Mark as installed
	installed[moduleKey] = true

	// Update lock file entry (only for local installs)
	if !global {
		contentHash := sha256.Sum256(content)
		updateLockEntry(lock, author, name, resolvedVersion, versionInfo.Commit,
			map[string]string{"mod.ca": hex.EncodeToString(contentHash[:])})
	}

	fmt.Printf("%s+ %s/%s@%s\n", indent, author, name, resolvedVersion)

	// Install dependencies
	if len(meta.Dependencies) > 0 {
		fmt.Printf("%s  Dependencies:\n", indent)
		childPath := append(append([]string{}, path...), moduleKey)
		for depSpec, dep := range meta.Dependencies {
			depAuthor, depName, _, err := ParseModuleSpec(depSpec)
			if err != nil {
				return fmt.Errorf("invalid dependency spec %q: %w", depSpec, err)
			}

			if err := installModuleRecursive(projectRoot, depAuthor, depName, dep.Version, lock, installed, depth+1, global, childPath); err != nil {
				return fmt.Errorf("failed to install dependency %s: %w", depSpec, err)
			}
		}
	}

	return nil
}

// updateLockEntry updates or adds a module entry in the lock file
func updateLockEntry(lock *LockFile, author, name, version, commit string, files map[string]string) {
	// Remove existing entry if present
	newModules := make([]LockedModule, 0, len(lock.Modules)+1)
	for _, m := range lock.Modules {
		if m.Author != author || m.Name != name {
			newModules = append(newModules, m)
		}
	}

	// Add new entry
	newModules = append(newModules, LockedModule{
		Name:    name,
		Author:  author,
		Version: version,
		Commit:  commit,
		Files:   files,
	})
	lock.Modules = newModules
}
