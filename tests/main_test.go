package tests

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	dbBinary        string
	devBinary       string
	importmapBinary string
)

func TestMain(m *testing.M) {
	code, err := runTestMain(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(code)
}

func runTestMain(m *testing.M) (int, error) {
	wd, err := os.Getwd()
	if err != nil {
		return 0, err
	}
	root := filepath.Dir(wd)

	binDir, err := os.MkdirTemp("", "leapkit-tools-e2e-bin-*")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(binDir)

	for _, target := range []string{"db", "dev", "importmap"} {
		out := filepath.Join(binDir, target)
		if runtime.GOOS == "windows" {
			out += ".exe"
		}

		cmd := exec.Command("go", "build", "-o", out, "./"+target)
		cmd.Dir = root
		if output, err := cmd.CombinedOutput(); err != nil {
			return 0, fmt.Errorf("build %s tool: %w\n%s", target, err, output)
		}

		switch target {
		case "db":
			dbBinary = out
		case "dev":
			devBinary = out
		case "importmap":
			importmapBinary = out
		}
	}

	return m.Run(), nil
}

type commandResult struct {
	stdout   string
	stderr   string
	exitCode int
}

func (r commandResult) combined() string {
	if r.stderr == "" {
		return r.stdout
	}

	return r.stdout + "\n" + r.stderr
}

func runTool(t *testing.T, bin, dir string, env map[string]string, args ...string) commandResult {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = commandEnv(env)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("run %s %s: %v\nstdout:\n%s\nstderr:\n%s", bin, strings.Join(args, " "), err, stdout.String(), stderr.String())
		}
	}

	return commandResult{
		stdout:   stdout.String(),
		stderr:   stderr.String(),
		exitCode: code,
	}
}

func commandEnv(overrides map[string]string) []string {
	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		if _, ok := overrides[key]; ok {
			continue
		}
		env = append(env, item)
	}
	for key, value := range overrides {
		env = append(env, key+"="+value)
	}

	return env
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.b.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.b.String()
}

func waitForOutput(t *testing.T, buf *lockedBuffer, want string) string {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		output := buf.String()
		if strings.Contains(output, want) {
			return output
		}
		time.Sleep(20 * time.Millisecond)
	}

	t.Fatalf("timed out waiting for %q in output:\n%s", want, buf.String())
	return ""
}
