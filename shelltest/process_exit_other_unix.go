//go:build !windows && !linux && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !solaris

package shelltest

import "errors"

// No non-reaping exit observation is established for this build class. The
// owner fails closed rather than issuing a numeric signal after reaping.
func observeUnreapedExit(int, exitObservationMode) (bool, error) {
	return false, errExitObservationUnavailable
}

var errExitObservationUnavailable = errors.New("shelltest: non-reaping process exit observation unavailable on this host")
