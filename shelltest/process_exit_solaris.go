//go:build solaris

package shelltest

import (
	"errors"
	"fmt"
	"strconv"

	"golang.org/x/sys/unix"
)

// Solaris procfs reports POLLHUP when a process terminates. psinfo remains
// available for a zombie. Like the BSD and Linux observers, this does not reap
// the direct child; its PID remains reserved until the sole command.Wait.
// See proc(4), poll(2), and illumos prpoll. This build class is group-only.
func observeUnreapedExit(pid int, mode exitObservationMode) (exited bool, result error) {
	path := fmt.Sprintf("/proc/%d/psinfo", pid)
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return false, err //nolint:wrapcheck // The session owner provides observation context.
	}
	defer func() {
		if err := unix.Close(fd); err != nil {
			failure := childObservationError{
				operation: releaseExitObservation,
				cause:     err,
			}
			result = errors.Join(result, failure)
		}
	}()
	fds := [1]unix.PollFd{
		{
			Fd: int32(fd), //nolint:gosec // The native pollfd descriptor is a C int.
		},
	}
	wait := -1
	if mode == checkExit {
		wait = 0
	}
	for {
		n, err := unix.Poll(fds[:], wait)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return false, err //nolint:wrapcheck // The session owner provides observation context.
		}
		if n == 0 && mode == checkExit {
			return false, nil
		}
		if n == 1 {
			if fds[0].Revents&unix.POLLHUP != 0 {
				return true, nil
			}
			if fds[0].Revents != 0 {
				failure := procfsPollError{
					events: fds[0].Revents,
				}
				return false, failure
			}
		}
	}
}

type procfsPollError struct {
	events int16
}

func (e procfsPollError) Error() string {
	events := strconv.Itoa(int(e.events))
	return failureText("observe procfs process termination", events, nil)
}
