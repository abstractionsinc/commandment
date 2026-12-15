//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package shelltest

import (
	"errors"

	"golang.org/x/sys/unix"
)

// Register for NOTE_EXIT without reaping the child. An already-exited child
// may be reported as ESRCH at registration, but its PID remains reserved by
// the sole unreaped child owner. Native qualification is platform-specific.
func observeUnreapedExit(pid int, mode exitObservationMode) (exited bool, result error) {
	queue, err := unix.Kqueue()
	if err != nil {
		return false, err //nolint:wrapcheck // The session owner provides observation context.
	}
	defer func() {
		if err := unix.Close(queue); err != nil {
			failure := childObservationError{
				operation: releaseExitObservation,
				cause:     err,
			}
			result = errors.Join(result, failure)
		}
	}()
	var change unix.Kevent_t
	unix.SetKevent(&change, pid, unix.EVFILT_PROC, unix.EV_ADD|unix.EV_ONESHOT)
	change.Fflags = unix.NOTE_EXIT
	_, err = unix.Kevent(queue, []unix.Kevent_t{change}, nil, nil)
	if errors.Is(err, unix.ESRCH) {
		return true, nil
	}
	if err != nil {
		return false, err //nolint:wrapcheck // The session owner provides observation context.
	}
	var events [1]unix.Kevent_t
	var timeout *unix.Timespec
	if mode == checkExit {
		timeout = &unix.Timespec{}
	}
	for {
		n, err := unix.Kevent(queue, nil, events[:], timeout)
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
			if events[0].Flags&unix.EV_ERROR != 0 {
				return false, unix.Errno(events[0].Data) //nolint:gosec // EV_ERROR Data is the native errno.
			}
			if events[0].Fflags&unix.NOTE_EXIT != 0 {
				return true, nil
			}
		}
	}
}
