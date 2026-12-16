package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

func TestDevToolEndToEnd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("dev e2e test sends SIGTERM and relies on a POSIX shell")
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Procfile"), []byte("web: sh ./worker.sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	worker := "#!/bin/sh\necho worker-started\nwhile true; do sleep 1; done\n"
	if err := os.WriteFile(filepath.Join(dir, "worker.sh"), []byte(worker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(devBinary)
	cmd.Dir = dir
	cmd.Env = commandEnv(nil)

	output := new(lockedBuffer)
	cmd.Stdout = output
	cmd.Stderr = output

	if err := cmd.Start(); err != nil {
		t.Fatalf("start dev tool: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil && cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	})

	waitForOutput(t, output, "web |")
	waitForOutput(t, output, "worker-started")

	// Give the watcher time to register its watches, then trigger a reload.
	time.Sleep(200 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\n// changed\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitForOutput(t, output, "Restarted...")

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("signal dev tool: %v", err)
	}

	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()

	select {
	case err := <-waitCh:
		if err != nil {
			t.Fatalf("dev tool exited with error: %v\n%s", err, output.String())
		}
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("timed out waiting for dev tool to stop\n%s", output.String())
	}

	requireContains(t, output.String(), "Stopping...")
}
