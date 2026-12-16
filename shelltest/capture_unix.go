//go:build !windows

package shelltest

// The Windows native capture bootstrap is not supported on Unix.
func runNativeCapture() int { return helperUsageExitCode }
