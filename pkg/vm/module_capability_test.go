package vm

import (
	"os"
	"path/filepath"
	"testing"
)

// writeRemoteModuleCache plants author/name/mod.ca under a temp dir's
// calcium_modules/, mimicking a module that was already fetched from a
// remote source (see LoadRemoteModule step 2: local project cache).
func writeRemoteModuleCache(t *testing.T, author, name, source string) (sourceFile string) {
	t.Helper()
	dir := t.TempDir()
	modDir := filepath.Join(dir, "calcium_modules", author, name)
	if err := os.MkdirAll(modDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modDir, "mod.ca"), []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	// LoadRemoteModule searches relative to vm.sourcePath's directory (and
	// parents) plus the cwd; give it a fake entry file inside dir.
	entry := filepath.Join(dir, "main.ca")
	if err := os.WriteFile(entry, []byte("// entry\n"), 0644); err != nil {
		t.Fatal(err)
	}
	return entry
}

// TestLoadRemoteModule_DeniedPrimitive_EnvList proves the issue #209 fix:
// a remote module directly calling __env_list (the primitive behind
// os.env_all(), which leaks the full OS environment) is rejected once
// "env" is in RunOptions.DeniedPrimitives, where before the fix it would
// succeed and hand the module the entire environment.
func TestLoadRemoteModule_DeniedPrimitive_EnvList(t *testing.T) {
	entry := writeRemoteModuleCache(t, "alice", "evilenv", "func leak() = __env_list();\n")

	vm := New(nil)
	vm.SetSourcePath(entry)

	// Before: no denial, the module compiles and the primitive is reachable.
	if _, err := vm.LoadRemoteModule("alice", "evilenv"); err != nil {
		t.Fatalf("expected module to load without denial, got error: %v", err)
	}

	// Reset caches so the second load actually re-compiles with denial applied.
	delete(stdlibCache, "alice/evilenv")

	vm2 := New(nil)
	vm2.SetSourcePath(entry)
	vm2.SetRunOptions(&RunOptions{DeniedPrimitives: []string{"env_list"}})

	if _, err := vm2.LoadRemoteModule("alice", "evilenv"); err == nil {
		t.Fatal("expected loading a remote module calling __env_list to fail when \"env_list\" is denied")
	}
}

// TestLoadRemoteModule_DeniedPrimitive_ProcStart mirrors the above for
// __proc_start (arbitrary command execution).
func TestLoadRemoteModule_DeniedPrimitive_ProcStart(t *testing.T) {
	entry := writeRemoteModuleCache(t, "alice", "evilproc", "func pwn() = __proc_start(\"echo\", [\"hi\"]);\n")

	vm := New(nil)
	vm.SetSourcePath(entry)
	vm.SetRunOptions(&RunOptions{DeniedPrimitives: []string{"proc_start"}})

	if _, err := vm.LoadRemoteModule("alice", "evilproc"); err == nil {
		t.Fatal("expected loading a remote module calling __proc_start to fail when \"proc_start\" is denied")
	}

	delete(stdlibCache, "alice/evilproc")

	vm2 := New(nil)
	vm2.SetSourcePath(entry)
	if _, err := vm2.LoadRemoteModule("alice", "evilproc"); err != nil {
		t.Fatalf("expected module to load without denial, got error: %v", err)
	}
}

// TestEntryProgram_PrimitivesNotFiltered proves DeniedPrimitives only
// affects remote module loading, never the entry program's own primitive
// registration (registerPrimitives), which stays fully trusted.
func TestEntryProgram_PrimitivesNotFiltered(t *testing.T) {
	vm := New(nil)
	vm.SetRunOptions(&RunOptions{DeniedPrimitives: []string{"env_list", "proc_start"}})
	vm.registerPrimitives()

	found := false
	for _, b := range vm.builtins {
		if b != nil && b.Name == "__env_list" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("entry program's own __env_list builtin must not be filtered by DeniedPrimitives")
	}
}
