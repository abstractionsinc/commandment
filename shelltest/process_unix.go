//go:build !windows

package shelltest

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"time"

	"golang.org/x/sys/unix"
)

// unixSessionRelease retains the actual release outcome and the direct
// child's non-reaping observation at that frontier.
type unixSessionRelease struct {
	err         error
	exitedFirst bool
}

// unixChild owns the command and, after Start, the session identity pinned
// by its unreaped leader. Observation, authorized release and status consumption
// have distinct lifetimes. Only this owner calls Wait.
type unixChild struct {
	command *exec.Cmd
	session unixSessionRelease

	observationDone chan struct{}
	releaseDone     chan struct{}
	settlementDone  chan struct{}

	observationErr error
	waitErr        error
}

func ownUnixCommand(command *exec.Cmd) *unixChild {
	child := &unixChild{
		command:         command,
		observationDone: make(chan struct{}),
		releaseDone:     make(chan struct{}),
		settlementDone:  make(chan struct{}),
	}
	return child
}

func (c *unixChild) startObservation() {
	go c.observeAndReap()
}

type exitObservationMode uint8

const (
	awaitExit exitObservationMode = iota
	checkExit
)

func (c *unixChild) observeAndReap() {
	_, err := observeUnreapedExit(c.command.Process.Pid, awaitExit)
	if err != nil {
		c.observationErr = childObservationError{
			operation: observeUnreapedChild,
			cause:     err,
		}
	}
	close(c.observationDone)
	<-c.releaseDone
	c.waitErr = c.command.Wait()
	close(c.settlementDone)
}

func (c *unixChild) observation() (bool, error) {
	select {
	case <-c.observationDone:
		return true, c.observationErr
	default:
		return false, nil
	}
}

// terminate is called once by the use-specific controller. It authorizes
// reaping even if release failed; the child retains eventual Wait custody.
func (c *unixChild) terminate() error {
	defer close(c.releaseDone)
	c.session = c.releaseSession()
	return c.session.err
}

func (c *unixChild) releaseSession() unixSessionRelease {
	// The unreaped child pins its identity for the check and group release.
	exited, err := observeUnreapedExit(c.command.Process.Pid, checkExit)
	result := unixSessionRelease{
		exitedFirst: exited,
	}
	if err != nil {
		result.err = childObservationError{
			operation: observeBeforeRelease,
			cause:     err,
		}
		// Without that identity proof use only the stable Process handle.
		// ECHILD can mean the status is already consumed elsewhere.
		if !errors.Is(err, unix.ECHILD) {
			killErr := c.command.Process.Kill()
			if !errors.Is(killErr, os.ErrProcessDone) {
				result.err = errors.Join(result.err, killErr)
			}
		}
		return result
	}
	result.err = releaseOwnedSession(c.command.Process)
	return result
}

func (c *unixChild) awaitSettlement(ctx context.Context) bool {
	return awaitDone(ctx, c.settlementDone)
}

func releaseOwnedSession(process *os.Process) error {
	// The unreaped direct leader pins its process group; Process.Kill retains
	// the native process identity. The group attempt covers ordinary jobs on
	// old Linux kernels without requiring a PID handle for every member.
	leaderErr := process.Kill()
	if errors.Is(leaderErr, os.ErrProcessDone) {
		leaderErr = nil
	}
	groupErr := unix.Kill(-process.Pid, unix.SIGKILL)
	if errors.Is(groupErr, unix.ESRCH) {
		groupErr = nil
	}
	now := time.Now()
	deadline := now.Add(sessionSweepTimeout)
	return finishSessionRelease(process.Pid, deadline, leaderErr, groupErr)
}

func retryableProcessStart(err error) bool {
	return errors.Is(err, unix.ETXTBSY) || errors.Is(err, unix.EPERM)
}

type childObservationOperation string

const (
	observeUnreapedChild   childObservationOperation = "observe unreaped process exit"
	observeBeforeRelease   childObservationOperation = "observe process before session release"
	releaseExitObservation childObservationOperation = "release native process exit observation"
)

type childObservationError struct {
	operation childObservationOperation
	cause     error
}

func (e childObservationError) Error() string {
	return failureText(string(e.operation), "", e.cause)
}

func (e childObservationError) Unwrap() error { return e.cause }
