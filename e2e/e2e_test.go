// Package e2e exercises the compiled sub1 binary as a subprocess. The other
// packages test pure functions only; these tests build the actual artifact
// and verify exit codes, stdin handling, stdout/stderr routing, and on-disk
// effects through a real os.Exec boundary.
package e2e

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var binPath string

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "sub1-e2e-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "TestMain: mkdir:", err)
		os.Exit(2)
	}
	binPath = filepath.Join(tmp, "sub1")
	out, buildErr := exec.Command("go", "build", "-o", binPath, "..").CombinedOutput()
	if buildErr != nil {
		fmt.Fprintf(os.Stderr, "TestMain: go build failed: %v\n%s", buildErr, out)
		os.RemoveAll(tmp)
		os.Exit(2)
	}
	code := m.Run()
	os.RemoveAll(tmp)
	os.Exit(code)
}

type result struct {
	stdout   string
	stderr   string
	exitCode int
}

func runBin(t *testing.T, stdin string, args ...string) result {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Stdin = strings.NewReader(stdin)
	var so, se bytes.Buffer
	cmd.Stdout = &so
	cmd.Stderr = &se
	if err := cmd.Run(); err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); !ok {
			t.Fatalf("run %v: %v", args, err)
		}
	}
	return result{stdout: so.String(), stderr: se.String(), exitCode: cmd.ProcessState.ExitCode()}
}

func tempFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestE2E_help(t *testing.T) {
	r := runBin(t, "", "--help")
	if r.exitCode != 0 || r.stderr != "" {
		t.Errorf("exit = %d, stderr = %q", r.exitCode, r.stderr)
	}
	if !strings.Contains(r.stdout, "Usage:") {
		t.Errorf("stdout missing Usage:\n%s", r.stdout)
	}
}

func TestE2E_version(t *testing.T) {
	r := runBin(t, "", "--version")
	if r.exitCode != 0 || r.stderr != "" {
		t.Errorf("exit = %d, stderr = %q", r.exitCode, r.stderr)
	}
	if strings.TrimSpace(r.stdout) == "" {
		t.Error("version output empty")
	}
}

// Each kind of edit is made once, as the README shows it.
func TestE2E_edits(t *testing.T) {
	const content = "alpha\nbeta\ngamma\nbeta\n"
	for _, tt := range []struct {
		args               []string
		stdin, said, holds string
	}{
		{nil, "alpha\n====\nALPHA\n====\n", "replaced at line 1", "ALPHA\nbeta\ngamma\nbeta\n"},
		{[]string{"-n", "2", "-d", "%%"}, "beta\n%%\n====\n%%\n", "replaced at lines 2, 4", "alpha\n====\ngamma\n====\n"},
		{[]string{"--range"}, "alpha\n====\ngamma\n====\n====\n", "replaced lines 1-3 (3 lines)", "beta\n"},
	} {
		path := tempFile(t, content)
		got := runBin(t, tt.stdin, append(tt.args, path)...)
		if want := (result{stdout: path + ": " + tt.said + "\n"}); got != want {
			t.Errorf("%q: %+v, want %+v", tt.args, got, want)
		}
		if file, err := os.ReadFile(path); err != nil || string(file) != tt.holds {
			t.Errorf("%q: file = %q, %v; want %q", tt.args, file, err, tt.holds)
		}
	}
	path := tempFile(t, content)
	got := runBin(t, "alpha\n====\nA\n====\ngamma\n====\nG\n====\n", "--pairs", path)
	if want := (result{stdout: path + ": pair 1: replaced at line 1\n" + path + ": pair 2: replaced at line 3\n"}); got != want {
		t.Errorf("--pairs: %+v, want %+v", got, want)
	}
	if file, err := os.ReadFile(path); err != nil || string(file) != "A\nbeta\nG\nbeta\n" {
		t.Errorf("--pairs: file = %q, %v", file, err)
	}
}

// Text that is not there exactly once is not replaced, and nothing is written.
func TestE2E_mismatchLeavesTheFile(t *testing.T) {
	path := tempFile(t, "x\nx\n")
	r := runBin(t, "x\n====\ny\n====\n", path)
	if r.exitCode != 1 || r.stdout != "" || !strings.Contains(r.stderr, "found 2 times (lines 1, 2), expected 1") {
		t.Errorf("%+v", r)
	}
	if file, err := os.ReadFile(path); err != nil || string(file) != "x\nx\n" {
		t.Errorf("file = %q, %v", file, err)
	}
}

// A write that fails half way leaves the file as it was. A process that may
// not write a byte to any file stands for a full disk.
func TestE2E_failedWriteLeavesTheFile(t *testing.T) {
	path := tempFile(t, "x\n")
	cmd := exec.Command("sh", "-c", `ulimit -f 0; exec "$0" "$1"`, binPath, path)
	cmd.Stdin = strings.NewReader("x\n====\ny\n====\n")
	out, _ := cmd.CombinedOutput()
	if cmd.ProcessState.ExitCode() != 3 || !strings.Contains(string(out), "file too large") {
		t.Errorf("exit = %d: %s", cmd.ProcessState.ExitCode(), out)
	}
	if file, err := os.ReadFile(path); err != nil || string(file) != "x\n" {
		t.Errorf("file = %q, %v", file, err)
	}
}

// readmeBlock returns the body of the first fenced block in README.md that
// opens with the given line.
func readmeBlock(t *testing.T, opening string) string {
	t.Helper()
	readme, err := os.ReadFile(filepath.Join("..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	marker := opening + "\n"
	start := strings.Index(string(readme), marker)
	if start < 0 {
		t.Fatalf("README.md has no %q block", opening)
	}
	rest := string(readme)[start+len(marker):]
	before, _, ok := strings.Cut(rest, "```")
	if !ok {
		t.Fatalf("README.md %q block is not closed", opening)
	}
	return before
}

// The README quotes --help verbatim; keep the two from drifting apart.
func TestE2E_readmeQuotesHelp(t *testing.T) {
	quoted := readmeBlock(t, "```\n$ sub1 --help")
	if got := runBin(t, "", "--help").stdout; got != quoted {
		t.Errorf("README help block differs from --help output\n--- README ---\n%s\n--- --help ---\n%s", quoted, got)
	}
}

// The README quotes the agent instructions verbatim too, in the markdown
// block that readers paste into their own instruction file.
func TestE2E_readmeQuotesInstructions(t *testing.T) {
	quoted := readmeBlock(t, "```markdown")
	if got := runBin(t, "", "--instructions").stdout; got != quoted {
		t.Errorf("README instructions block differs from --instructions output\n--- README ---\n%s\n--- --instructions ---\n%s", quoted, got)
	}
}
