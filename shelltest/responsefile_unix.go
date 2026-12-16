//go:build !windows

package shelltest

import (
	"context"
	"errors"
	"io"
	"math"
	"os"

	"golang.org/x/sys/unix"
)

// readResponseFile acquires the requested host path exactly once. A
// FIFO needs nonblocking acquisition and read so that a canceled bridge owner
// can join its handler rather than wait for an unrelated writer/EOF. Ordinary
// files retain the host's native read semantics and unlimited acquisition.
func readResponseFile(ctx context.Context, path string) (_ []byte, result error) {
	// #nosec G304 -- ResponseFileAccess supplies the exact process path to acquire.
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		failure := &os.PathError{
			Op:   "open",
			Path: path,
			Err:  err,
		}
		return nil, failure
	}
	file := os.NewFile(uintptr(fd), path)
	if file == nil {
		closeErr := unix.Close(fd)
		failure := &os.PathError{
			Op:   "open",
			Path: path,
			Err:  unix.EBADF,
		}
		return nil, errors.Join(failure, closeErr)
	}
	defer func() {
		if err := file.Close(); err != nil {
			failure := responseSourceError{
				operation: closeResponseSource,
				cause:     err,
			}
			result = errors.Join(result, failure)
		}
	}()
	info, err := file.Stat()
	if err != nil {
		failure := responseSourceError{
			operation: inspectResponseSource,
			cause:     err,
		}
		return nil, failure
	}
	if info.Mode()&os.ModeNamedPipe == 0 {
		// A regular file/device may still block in native host I/O. Do not
		// turn source style into a new resource limit or file-kind policy.
		data, err := io.ReadAll(file)
		if err != nil {
			return nil, err //nolint:wrapcheck // File.Read already owns the native path; the loader adds response-file context.
		}
		return data, nil
	}
	return readResponseFIFO(ctx, fd, path)
}

const responsePollMillis = 25

func readResponseFIFO(ctx context.Context, fd int, path string) ([]byte, error) {
	if fd > math.MaxInt32 {
		failure := &os.PathError{
			Op:   "poll",
			Path: path,
			Err:  unix.EBADF,
		}
		return nil, failure
	}
	var data []byte
	var buffer [32 * 1024]byte
	fds := [1]unix.PollFd{
		{
			Fd:     int32(fd), // #nosec G115 -- fd was checked against MaxInt32 above.
			Events: unix.POLLIN | unix.POLLHUP | unix.POLLERR,
		},
	}
	for {
		if cause := context.Cause(ctx); cause != nil {
			return nil, cause //nolint:wrapcheck // The response-file loader owns the path and read context.
		}
		// A bounded readiness poll is a cancellation checkpoint, not a
		// response-byte quota or a fixed acquisition deadline. In particular
		// no-writer acquisition is not an immediate successful empty read.
		n, err := unix.Poll(fds[:], responsePollMillis)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			failure := &os.PathError{
				Op:   "poll",
				Path: path,
				Err:  err,
			}
			return nil, failure
		}
		if n == 0 {
			continue
		}
		if cause := context.Cause(ctx); cause != nil {
			return nil, cause //nolint:wrapcheck // The response-file loader owns the path and read context.
		}
		count, err := unix.Read(fd, buffer[:])
		if count > 0 {
			data = append(data, buffer[:count]...)
		}
		if errors.Is(err, unix.EINTR) || errors.Is(err, unix.EAGAIN) {
			continue
		}
		if err != nil {
			failure := &os.PathError{
				Op:   "read",
				Path: path,
				Err:  err,
			}
			return nil, failure
		}
		if count == 0 {
			return data, nil
		}
	}
}

type responseSourceOperation string

const (
	closeResponseSource   responseSourceOperation = "close response-file source"
	inspectResponseSource responseSourceOperation = "inspect response-file source"
)

type responseSourceError struct {
	operation responseSourceOperation
	cause     error
}

func (e responseSourceError) Error() string {
	return failureText(string(e.operation), "", e.cause)
}

func (e responseSourceError) Unwrap() error { return e.cause }
