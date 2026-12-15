package main

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func selectedExampleBuildEnv() []string {
	keys := []string{
		"PATH",
		"HOME",
		"USERPROFILE",
		"GOCACHE",
		"GOMODCACHE",
		"GOPATH",
		"GOROOT",
		"GOTOOLCHAIN",
		"GOENV",
		"TMPDIR",
		"TMP",
		"TEMP",
		"CC",
		"CXX",
		"CGO_ENABLED",
		"GOOS",
		"GOARCH",
		"SYSTEMROOT",
		"COMSPEC",
		"WINDIR",
		"PATHEXT",
	}
	env := make([]string, 0, len(keys)+2)
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	env = append(env, "GOWORK=off", "GOPROXY=off")
	return env
}

func selectedExampleHostEnv() []string {
	keys := []string{
		"PATH",
		"HOME",
		"USERPROFILE",
		"TMPDIR",
		"TMP",
		"TEMP",
		"SYSTEMROOT",
		"COMSPEC",
		"WINDIR",
	}
	env := make([]string, 0, len(keys))
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env
}

func TestInterruptReachesDeclaredEndpoint(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("real interrupt example requires a Unix-like host")
	}

	buildCtx, buildCancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer buildCancel()
	executable := filepath.Join(t.TempDir(), "interrupt")
	// #nosec G204 G702 -- Build the current example package with the local Go toolchain.
	buildCmd := exec.CommandContext(buildCtx, "go", "build", "-o", executable, ".")
	buildCmd.Env = selectedExampleBuildEnv()
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build interrupt example: %v, context %v, output %s", err, buildCtx.Err(), output)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "listen")
	cmd.Env = selectedExampleHostEnv()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe() error = %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	reader := bufio.NewReader(stdout)
	line, err := reader.ReadString('\n')
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("read readiness line error = %v; stderr = %q", err, stderr.String())
	}
	if line != "listening for signals\n" {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("readiness line = %q", line)
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("Signal() error = %v", err)
	}
	line, err = reader.ReadString('\n')
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("read signal line error = %v; stderr = %q", err, stderr.String())
	}
	if line != "signal received\n" {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("signal line = %q", line)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("Wait() error = %v; stderr = %q", err, stderr.String())
	}
	if ctx.Err() != nil {
		t.Fatalf("interrupt child timed out: %v", ctx.Err())
	}
}
