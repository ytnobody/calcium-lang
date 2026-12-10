package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/peterh/liner"
	"github.com/ytnobody/calcium-lang/pkg/bytecode"
	"github.com/ytnobody/calcium-lang/pkg/value"
)

// TestMainRecoversPanicWithoutLeakingPaths reproduces issue #192: a crafted
// .bone file whose OpConstant index is out of range for the constant pool
// used to make the VM panic with a Go runtime error, printing a full stack
// trace (with build-machine absolute paths) to stderr before main()'s
// recover() was added. Issue #190's bytecode validation (pkg/bytecode's
// Deserialize) now rejects this exact crafted input with a clean error
// before the VM ever runs it, so this case no longer exercises recover() at
// all - that's a strictly better outcome, not a regression, so the
// assertion only requires no path/stack-trace leak and a clean non-zero
// exit, not that the message specifically came from recover(). Re-exec
// ourselves as the real binary (the Go self-exec test pattern) since both
// the panic path and the validation-error path call os.Exit, which would
// kill the test process if called in-process.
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
	if !strings.Contains(output, "internal error:") && !strings.Contains(output, "invalid bytecode") {
		t.Errorf("expected either a recovered-panic \"internal error:\" message or a clean bytecode validation error, got:\n%s", output)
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

// TestSaveHistoryFilePermissions reproduces issue #213: cmd/calcium's own
// saveHistory (distinct from pkg/repl's, already fixed in #193) must create
// the history file with 0600 permissions, not world/group readable, since
// it may contain secrets typed during the REPL session.
func TestSaveHistoryFilePermissions(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)

	line := liner.NewLiner()
	defer line.Close()
	line.AppendHistory("secret token")

	saveHistory(line)

	histFile := historyFilePath()
	info, err := os.Stat(histFile)
	if err != nil {
		t.Fatalf("failed to stat history file: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0600 {
		t.Errorf("expected history file mode 0600, got %o", mode)
	}
}
