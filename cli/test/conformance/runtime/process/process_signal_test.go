package conformance

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os/exec"
	"testing"
	"time"
)

const processSignalProcessSignalReady = "COMMANDMENT_PROCESS_SIGNAL_READY"

func TestRunFromProcessAbortTerminatesWithSelectedCode(t *testing.T) {
	t.Parallel()
	executable := buildProcessFixture(t, "./testdata/processsignal", "processsignal")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	// #nosec G204 G702 -- Execute only the test-built fixture binary with a fixed mode argument.
	command := exec.CommandContext(ctx, executable, "abort")
	command.Env = selectedProcessHostEnv()
	configureProcessSignalChild(command)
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
		t.Fatalf("process Abort child readiness = %q, scan error = %v, stderr = %s", scanner.Text(), scanner.Err(), stderr.String())
	}
	if err := sendProcessInterrupt(command); err != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		t.Fatalf("send process interrupt: %v", err)
	}
	err = command.Wait()
	if ctx.Err() != nil {
		t.Fatalf("process Abort child timed out: %v: %s", ctx.Err(), stderr.String())
	}
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		t.Fatalf("RunFromProcess Abort child error = %v, want exit status 23: %s", err, stderr.String())
	}
	if code := exitErr.ExitCode(); code != 23 {
		t.Fatalf("RunFromProcess Abort exit code = %d, want 23: %s", code, stderr.String())
	}
}
