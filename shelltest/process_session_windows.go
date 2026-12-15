//go:build windows

package shelltest

import (
	"context"
	"errors"
	"os/exec"
	"strconv"

	"golang.org/x/sys/windows"
)

// windowsChild owns one stable native identity and the selected handle-use
// and disposal operations. Both acquisitions share one observation/release barrier.
type windowsChild struct {
	withHandle           func(func(windows.Handle) error) error
	dispose              func() error
	observationDone      chan struct{}
	releaseDone          chan struct{}
	settlementDone       chan struct{}
	observationErr       error
	statusErr            error
	settlementErr        error
	exitCode             uint32
	exitCodeKnown        bool
	exitedFirst          bool
	terminationRequested bool
}

func ownWindowsProcess(process windows.Handle) *windowsChild {
	withHandle := func(use func(windows.Handle) error) error {
		return use(process)
	}
	dispose := func() error {
		return windows.CloseHandle(process)
	}
	child := &windowsChild{
		withHandle:      withHandle,
		dispose:         dispose,
		observationDone: make(chan struct{}),
		releaseDone:     make(chan struct{}),
		settlementDone:  make(chan struct{}),
	}
	return child
}

func ownWindowsCommand(command *exec.Cmd) *windowsChild {
	withHandle := func(use func(windows.Handle) error) error {
		var nativeErr error
		invoke := func(handle uintptr) {
			nativeErr = use(windows.Handle(handle))
		}
		err := command.Process.WithHandle(invoke)
		return errors.Join(err, nativeErr)
	}
	child := &windowsChild{
		withHandle:      withHandle,
		dispose:         command.Wait,
		observationDone: make(chan struct{}),
		releaseDone:     make(chan struct{}),
		settlementDone:  make(chan struct{}),
	}
	return child
}

func (c *windowsChild) startObservation() { go c.observeAndDispose() }

func (c *windowsChild) observeAndDispose() {
	observe := func(handle windows.Handle) error {
		status, err := windows.WaitForSingleObject(handle, windows.INFINITE)
		if err != nil {
			return err
		}
		if status != windows.WAIT_OBJECT_0 {
			failure := childStatusError{
				operation: observeChildExit,
				status:    status,
			}
			return failure
		}
		c.statusErr = windows.GetExitCodeProcess(handle, &c.exitCode)
		c.exitCodeKnown = c.statusErr == nil
		return nil
	}
	c.observationErr = c.withHandle(observe)
	close(c.observationDone)
	// The controller owns process and job release. Neither a wait deadline
	// nor observation may consume the handle while that release is active.
	<-c.releaseDone
	c.settlementErr = c.dispose()
	close(c.settlementDone)
}

func (c *windowsChild) observation() (bool, error) {
	select {
	case <-c.observationDone:
		return true, c.observationErr
	default:
		return false, nil
	}
}

// requestTermination records the actual native release frontier. A matching
// exit code alone is not evidence of an owned termination request.
func (c *windowsChild) requestTermination(code uint32) error {
	terminate := func(handle windows.Handle) error {
		status, err := windows.WaitForSingleObject(handle, 0)
		if err == nil && status == windows.WAIT_OBJECT_0 {
			c.exitedFirst = true
			return nil
		}
		var observationErr error
		if err != nil {
			observationErr = err
		} else if status != uint32(windows.WAIT_TIMEOUT) {
			observationErr = childStatusError{
				operation: observeChildBeforeRelease,
				status:    status,
			}
		}
		err = windows.TerminateProcess(handle, code)
		if err == nil {
			c.terminationRequested = true
			return observationErr
		}
		status, waitErr := windows.WaitForSingleObject(handle, 0)
		if waitErr == nil && status == windows.WAIT_OBJECT_0 {
			c.exitedFirst = true
			return observationErr
		}
		return errors.Join(observationErr, err, waitErr)
	}
	return c.withHandle(terminate)
}

func (c *windowsChild) finishRelease() { close(c.releaseDone) }

func (c *windowsChild) awaitSettlement(ctx context.Context) bool {
	return awaitDone(ctx, c.settlementDone)
}

func (c *windowsChild) independentExit(code uint32, subject childExitSubject) error {
	if !c.exitCodeKnown {
		return nil
	}
	if c.exitCode == 0 {
		return nil
	}
	if !c.exitedFirst && c.terminationRequested && c.exitCode == code {
		return nil
	}
	failure := childExitError{
		operation: subject,
		status:    c.exitCode,
	}
	return failure
}

type childStatusOperation string

const (
	observeChildExit          childStatusOperation = "observe native child exit"
	observeChildBeforeRelease childStatusOperation = "observe native child before release"
)

type childStatusError struct {
	operation childStatusOperation
	status    uint32
}

func (e childStatusError) Error() string {
	status := strconv.FormatUint(uint64(e.status), 10)
	return failureText(string(e.operation), status, nil)
}

type childExitSubject string

const (
	shellChildExit   childExitSubject = "shell process exited with nonzero status"
	captureChildExit childExitSubject = "native capture child exited with nonzero status"
)

type childExitError struct {
	operation childExitSubject
	status    uint32
}

func (e childExitError) Error() string {
	status := strconv.FormatUint(uint64(e.status), 10)
	return failureText(string(e.operation), status, nil)
}
