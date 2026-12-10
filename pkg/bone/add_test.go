package bone

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newDepsMockServer creates a mock registry+source server whose meta.toml
// dependencies are driven by depsOf: "author/name" -> list of "author/name"
// dependency keys. Used to simulate crafted meta.toml dependency graphs
// (cycles, long chains) without hitting the real network.
func newDepsMockServer(t *testing.T, depsOf map[string][]string) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.Trim(r.URL.Path, "/")
		segs := strings.Split(path, "/")

		switch {
		case strings.HasSuffix(path, "/mod.ca"):
			fmt.Fprint(w, "namespace m;\n")
		case strings.HasSuffix(path, "/meta.toml") && len(segs) == 5:
			author, name := segs[2], segs[3]
			key := author + "/" + name
			var depsBlock strings.Builder
			for _, depKey := range depsOf[key] {
				fmt.Fprintf(&depsBlock, "\"%s\" = \"^1.0.0\"\n", depKey)
			}
			fmt.Fprintf(w, `name = "%s"
author = "%s"
description = "test"
entry = "mod.ca"
source_url = "%s"
[dependencies]
%s`, name, author, srv.URL, depsBlock.String())
		case len(segs) == 5:
			// version file (e.g. latest.toml, 1.0.0.toml)
			fmt.Fprint(w, `version = "1.0.0"
tag = "v1.0.0"
commit = "abc1234567890"
published = "2024-01-01"
`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	useTLSClient(t, srv)
	return srv
}

// TestInstallModuleRecursive_DetectsCycle is the regression test for issue
// #208: a crafted meta.toml dependency cycle (a/x -> b/y -> a/x) must return
// a clear error instead of recursing forever and crashing the process.
func TestInstallModuleRecursive_DetectsCycle(t *testing.T) {
	srv := newDepsMockServer(t, map[string][]string{
		"cyc/a": {"cyc/b"},
		"cyc/b": {"cyc/a"},
	})
	cleanup := setMockRegistry(t, srv.URL)
	defer cleanup()

	tmpDir := t.TempDir()
	lock := &LockFile{Modules: []LockedModule{}}
	installed := make(map[string]bool)

	err := installModuleRecursive(tmpDir, "cyc", "a", "", lock, installed, 0, true, nil)
	if err == nil {
		t.Fatal("expected a circular dependency error, got nil")
	}
	if !strings.Contains(err.Error(), "circular dependency") {
		t.Errorf("error = %q, want it to mention a circular dependency", err.Error())
	}
	if !strings.Contains(err.Error(), "cyc/a") || !strings.Contains(err.Error(), "cyc/b") {
		t.Errorf("error = %q, want it to name the cycle chain", err.Error())
	}
}

// TestInstallModuleRecursive_DepthLimit is the regression test for issue
// #208: a long (but acyclic) dependency chain crafted by a malicious
// registry must be rejected once it exceeds the depth limit, instead of
// recursing without bound and overflowing the stack.
func TestInstallModuleRecursive_DepthLimit(t *testing.T) {
	const chainLen = maxDependencyDepth + 10
	depsOf := make(map[string][]string, chainLen)
	for i := 0; i < chainLen; i++ {
		depsOf[fmt.Sprintf("chain/m%d", i)] = []string{fmt.Sprintf("chain/m%d", i+1)}
	}

	srv := newDepsMockServer(t, depsOf)
	cleanup := setMockRegistry(t, srv.URL)
	defer cleanup()

	tmpDir := t.TempDir()
	lock := &LockFile{Modules: []LockedModule{}}
	installed := make(map[string]bool)

	err := installModuleRecursive(tmpDir, "chain", "m0", "", lock, installed, 0, true, nil)
	if err == nil {
		t.Fatal("expected a dependency-chain-too-deep error, got nil")
	}
	if !strings.Contains(err.Error(), "too deep") {
		t.Errorf("error = %q, want it to mention the chain is too deep", err.Error())
	}
}
