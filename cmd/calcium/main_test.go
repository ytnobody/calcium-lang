package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ytnobody/calcium-lang/pkg/bytecode"
	"github.com/ytnobody/calcium-lang/pkg/value"
)

// TestMainRecoversPanicWithoutLeakingPaths reproduces issue #192: a crafted
// .bone file whose OpConstant index is out of range for the constant pool
// makes the VM panic with a Go runtime error. Before the recover() in main(),
// this printed a full stack trace (with build-machine absolute paths) to
// stderr. Re-exec ourselves as the real binary (the Go self-exec test
// pattern) since the panic path calls os.Exit, which would kill the test
// process if called in-process.
func TestMainRecoversPanicWithoutLeakingPaths(t *testing.T) {
	if os.Getenv("CALCIUM_TEST_SUBPROCESS") == "1" {
		os.Args = []string{"calcium", "run", os.Getenv("CALCIUM_TEST_BONE_FILE")}
		main()
		return
	}

	dir := t.TempDir()
	boneFile := filepath.Join(dir, "trunc.bone")
	cb := &bytecode.CompiledBytecode{
		Instructions: bytecode.Make(bytecode.OpConstant, 5), // index 5 into an empty constant pool
		Constants:    []value.Value{},
	}
	data, err := cb.Serialize()
	if err != nil {
		t.Fatalf("failed to serialize crafted bytecode: %v", err)
	}
	if err := os.WriteFile(boneFile, data, 0644); err != nil {
		t.Fatalf("failed to write crafted bytecode: %v", err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestMainRecoversPanicWithoutLeakingPaths")
	cmd.Env = append(os.Environ(),
		"CALCIUM_TEST_SUBPROCESS=1",
		"CALCIUM_TEST_BONE_FILE="+boneFile,
	)
	out, runErr := cmd.CombinedOutput()
	if runErr == nil {
		t.Fatalf("expected the subprocess to exit non-zero after recovering the panic, output:\n%s", out)
	}

	output := string(out)
	if !strings.Contains(output, "internal error:") {
		t.Errorf("expected an \"internal error:\" message, got:\n%s", output)
	}
	if strings.Contains(output, "goroutine ") {
		t.Errorf("stderr leaked a goroutine stack trace:\n%s", output)
	}
	if strings.Contains(output, dir) || strings.Contains(output, ".go:") {
		t.Errorf("stderr leaked a filesystem path:\n%s", output)
	}
}

func TestParseRunArgsAllowSecretWrite(t *testing.T) {
	opts := parseRunArgs([]string{
		"--allow-secret-write=entry",
		"--allow-secret-write", "./lib/auth.ca",
		"main.ca",
	})
	if len(opts.allowSecretWrite) != 2 {
		t.Fatalf("expected 2 allowed modules, got %v", opts.allowSecretWrite)
	}
	if opts.allowSecretWrite[0] != "entry" || opts.allowSecretWrite[1] != "./lib/auth.ca" {
		t.Errorf("unexpected allowlist: %v", opts.allowSecretWrite)
	}
	if opts.file != "main.ca" {
		t.Errorf("expected file main.ca, got %q", opts.file)
	}
}
