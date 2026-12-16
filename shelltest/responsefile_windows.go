//go:build windows

package shelltest

import (
	"context"
	"os"
)

// Windows host filesystem access retains native path and pipe semantics.
// There is no general Windows preemptive cancellation guarantee for a
// synchronous host open/read; first-party owners check the context at both
// boundaries through loadResponseFile.
func readResponseFile(_ context.Context, path string) ([]byte, error) {
	// #nosec G304 -- ResponseFileAccess supplies the exact process path to acquire.
	//nolint:wrapcheck // loadResponseFile owns native read failure classification.
	return os.ReadFile(path)
}
