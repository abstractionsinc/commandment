//go:build !windows

package conformance

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func configureProcessSignalChild(*exec.Cmd) {}

func sendProcessInterrupt(command *exec.Cmd) error {
	if err := command.Process.Signal(os.Interrupt); err != nil {
		return fmt.Errorf("send child interrupt: %w", err)
	}
	return nil
}

func TestRunFromProcessReraiseRestoresUnixDefaultAndTerminatesBySignal(t *testing.T) {
	t.Parallel()
	executable := buildProcessFixture(t, "./testdata/processsignal", "processsignal")
	const attempts = 8
	for attempt := range attempts {
		t.Run(fmt.Sprintf("attempt-%02d", attempt+1), func(t *testing.T) {
			t.Parallel()
			assertRunFromProcessReraiseTerminatesBySignal(t, executable)
		})
	}
}

func assertRunFromProcessReraiseTerminatesBySignal(t *testing.T, executable string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	// #nosec G204 G702 -- Execute only the test-built fixture binary with a fixed mode argument.
	command := exec.CommandContext(ctx, executable, "reraise")
	command.Env = selectedProcessHostEnv()
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() || scanner.Text() != processSignalProcessSignalReady {
		_ = command.Process.Kill()
		_ = command.Wait()
		t.Fatalf("process Reraise child readiness = %q, scan error = %v, stderr = %s", scanner.Text(), scanner.Err(), stderr.String())
	}
	if err := command.Process.Signal(syscall.SIGTERM); err != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		t.Fatalf("send SIGTERM: %v", err)
	}
	err = command.Wait()
	if ctx.Err() != nil {
		t.Fatalf("process Reraise child timed out: %v: %s", ctx.Err(), stderr.String())
	}
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		t.Fatalf("RunFromProcess Reraise child error = %v, want SIGTERM termination: %s", err, stderr.String())
	}
	status, ok := exitErr.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != syscall.SIGTERM {
		t.Fatalf("RunFromProcess Reraise wait status = %v, want SIGTERM termination: %s", exitErr.Sys(), stderr.String())
	}
}
