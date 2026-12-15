//go:build !windows

package shelltest_test

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// The closed-reader case is a native stdout delivery failure, not a
// malformed frame or an arbitrary process exit. A closed pipe on stdout
// terminates the Go helper with SIGPIPE on Unix.
func helperClosedOutputExit(exit *exec.ExitError) bool {
	status, ok := exit.Sys().(syscall.WaitStatus)
	return ok && status.Signaled() && status.Signal() == syscall.SIGPIPE
}

func helperDiagnosticExit(exit *exec.ExitError, stderr, subject string) bool {
	return exit.ExitCode() == 2 && subject != "" && strings.Contains(stderr, subject)
}

// A direct helper has distinct protocol output and diagnostic streams. A
// diagnostic on stdout is itself an invalid native response.
func captureHelperOutput(ctx context.Context, cmd *exec.Cmd) capturedStreams {
	capture, err := startCapturedProcess(ctx, cmd, separateOutput)
	if capture == nil {
		result := capturedStreams{
			transport: err,
		}
		return result
	}
	result := capture.wait(ctx, time.Second)
	result.transport = errors.Join(err, result.transport)
	return result
}

func helperDiagnosticFailure(result capturedStreams, subject string) bool {
	if result.transport != nil {
		return false
	}
	if len(result.stdout) != 0 {
		return false
	}
	exit, ok := errors.AsType[*exec.ExitError](result.exit)
	if !ok {
		return false
	}
	stderr := string(result.stderr)
	return helperDiagnosticExit(exit, stderr, subject)
}
