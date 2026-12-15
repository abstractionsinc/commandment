//go:build windows

package conformance

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

const windowsStatusControlCExit uint32 = 0xC000013A

func configureProcessSignalChild(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
	}
}

func sendProcessInterrupt(command *exec.Cmd) error {
	dll, err := syscall.LoadDLL("kernel32.dll")
	if err != nil {
		return err
	}
	defer dll.Release()
	generate, err := dll.FindProc("GenerateConsoleCtrlEvent")
	if err != nil {
		return err
	}
	result, _, callErr := generate.Call(syscall.CTRL_BREAK_EVENT, uintptr(command.Process.Pid))
	if result == 0 {
		return callErr
	}
	return nil
}

func TestRunFromProcessReraiseTerminatesWindowsProcessWithControlCStatus(t *testing.T) {
	t.Parallel()
	executable := buildProcessFixture(t, "./testdata/processsignal", "processsignal")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	// #nosec G204 G702 -- Execute only the test-built fixture binary with a fixed mode argument.
	command := exec.CommandContext(ctx, executable, "reraise")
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
		t.Fatalf("Windows process Reraise child readiness = %q, scan error = %v, stderr = %s", scanner.Text(), scanner.Err(), stderr.String())
	}
	if err := sendProcessInterrupt(command); err != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		t.Fatalf("send Ctrl+Break: %v", err)
	}
	err = command.Wait()
	if ctx.Err() != nil {
		t.Fatalf("Windows process Reraise child timed out: %v: %s", ctx.Err(), stderr.String())
	}
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		t.Fatalf("RunFromProcess Reraise child error = %v, want terminal exit: %s", err, stderr.String())
	}
	if got := uint32(exitErr.ExitCode()); got != windowsStatusControlCExit {
		t.Fatalf("RunFromProcess Reraise exit status = %#x, want %#x: %s", got, windowsStatusControlCExit, stderr.String())
	}
}
