package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

type processHostOperation uint8

const (
	processCaptureEnvironment processHostOperation = iota + 1
	processCaptureDirectory
	processCheckResponseContext
	processResolveResponseFile
	processReadResponseFile
)

// processHostError retains the filesystem operation and path (when relevant),
// with the original reader, filesystem, or cancellation cause accessible.
type processHostError struct {
	operation processHostOperation
	path      string
	cause     error
}

func (e processHostError) Error() string {
	var operation string
	switch e.operation {
	case processCaptureEnvironment:
		operation = "cli: capture process environment"
	case processCaptureDirectory:
		operation = "cli: capture process working directory"
	case processCheckResponseContext:
		operation = "cli: check response-file context"
	case processResolveResponseFile:
		operation = "cli: resolve response file " + strconv.Quote(e.path)
	case processReadResponseFile:
		operation = "cli: read response file " + strconv.Quote(e.path)
	default:
		panic("cli: invalid process host failure operation")
	}
	return operation + ": " + e.cause.Error()
}

func (e processHostError) Unwrap() error { return e.cause }

// runApplicationFromProcess captures current-process inputs once and enters
// the same private Run engine used by Application.Run.
// Process capture is adapter work only; it does not pre-analyze or pre-expand
// command input.
func runApplicationFromProcess(ctx context.Context, app Application, options ProcessRequest) error {
	model := app.mustStaticProgram()
	application := model.Application()
	activationName := shellCompletionActivationName(application.name)
	if activationValue, present := os.LookupEnv(activationName); present {
		args := append([]string(nil), os.Args[1:]...)
		return serveCompletion(ctx, app, activationName, activationValue, args, os.Stdin, os.Stdout, options)
	}
	environment, workingDirectory, responseFiles, err := captureProcessHost()
	if err != nil {
		return err
	}
	availableSignals := app.availableSignalSources(true)
	defaults := slices.Clone(options.Defaults)
	request := RunRequest{
		Args:             os.Args[1:],
		Env:              environment,
		WorkingDirectory: workingDirectory,
		ResponseFiles:    responseFiles,
		Defaults:         defaults,
		Notify:           options.Notify,
		Stdin:            os.Stdin,
		Stdout:           os.Stdout,
		Stderr:           os.Stderr,
		Signals: SignalHost{
			Abort: processSignalAbort,
		},
	}

	return runApplication(ctx, app, availableSignals, request)
}

// captureProcessHost snapshots the process host inputs after activation validation.
// Ordinary Run captures immediately; shell completion invokes it only after the
// protocol prelude has been validated.
func captureProcessHost() (Env, string, ResponseFileAccess, error) {
	environ := os.Environ()
	environment, err := EnvFromEnviron(environ)
	if err != nil {
		failure := processHostError{
			operation: processCaptureEnvironment,
			cause:     err,
		}
		return nil, "", ResponseFileAccess{}, failure
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		failure := processHostError{
			operation: processCaptureDirectory,
			cause:     err,
		}
		return nil, "", ResponseFileAccess{}, failure
	}
	responseFiles := ResponseFileAccess{
		Load: processResponseFileLoad,
	}
	return environment, workingDirectory, responseFiles, nil
}

func processResponseFileLoad(ctx context.Context, request ResponseFileRequest) (ResponseFile, error) {
	return processResponseFileLoadBounded(ctx, request, 0)
}

// processResponseFileLoadBounded owns filesystem acquisition; an exact positive
// limit is supplied by the response expansion owner, not via context values.
func processResponseFileLoadBounded(ctx context.Context, request ResponseFileRequest, limit int) (ResponseFile, error) {
	if ctx.Err() != nil {
		cause := context.Cause(ctx)
		failure := processHostError{
			operation: processCheckResponseContext,
			cause:     cause,
		}
		return ResponseFile{}, failure
	}
	path := request.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(request.Base, path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		result := processHostError{
			operation: processResolveResponseFile,
			path:      request.Path,
			cause:     err,
		}
		return ResponseFile{}, result
	}
	// #nosec G304 -- response-file path is the requested host source, resolved above.
	file, err := os.Open(path)
	if err != nil {
		result := processHostError{
			operation: processReadResponseFile,
			path:      path,
			cause:     err,
		}
		return ResponseFile{}, result
	}
	var content []byte
	if limit > 0 {
		content, err = readResponseFileContent(file, limit)
	} else {
		content, err = io.ReadAll(file)
	}
	// A close failure belongs to this acquisition even when reading fails.
	closeErr := file.Close()
	if err = errors.Join(err, closeErr); err != nil {
		result := processHostError{
			operation: processReadResponseFile,
			path:      path,
			cause:     err,
		}
		return ResponseFile{}, result
	}
	if ctx.Err() != nil {
		cause := context.Cause(ctx)
		failure := processHostError{
			operation: processCheckResponseContext,
			cause:     cause,
		}
		return ResponseFile{}, failure
	}
	includeBase := filepath.Dir(path)
	responseFile := ResponseFile{
		Key:         path,
		Location:    path,
		IncludeBase: includeBase,
		Content:     content,
	}
	return responseFile, nil
}

// errResponseFileSourceBytesExceeded is private to first-party acquisition.
// The response expansion owner maps it to the existing source-bytes diagnostic.
var errResponseFileSourceBytesExceeded = errors.New("response file exceeds source-byte limit")

// readResponseFileContent acquires at most limit bytes, then probes one more.
// Separating the probe avoids int64(limit)+1 overflow at math.MaxInt.
// An exact-limit EOF is valid; a read/probe fault retains its original cause.
func readResponseFileContent(reader io.Reader, limit int) ([]byte, error) {
	limited := io.LimitReader(reader, int64(limit))
	content, err := io.ReadAll(limited)
	if err != nil || len(content) < limit {
		return content, err //nolint:wrapcheck // The process adapter wraps the I/O cause without changing its identity.
	}
	var extra [1]byte
	_, err = io.ReadFull(reader, extra[:])
	switch {
	case err == nil:
		return nil, errResponseFileSourceBytesExceeded
	case errors.Is(err, io.EOF):
		return content, nil
	default:
		return nil, err //nolint:wrapcheck // The process adapter owns the outward I/O error wrapper.
	}
}
