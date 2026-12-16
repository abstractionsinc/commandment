//go:build !windows && !linux

package shelltest

import (
	"errors"
	"time"
)

// Non-Linux Unix retains its group-only release contract. A no-op session
// sweep cannot discharge a failed native group/leader request.
func finishSessionRelease(_ int, _ time.Time, leaderErr, groupErr error) error {
	return errors.Join(leaderErr, groupErr)
}
