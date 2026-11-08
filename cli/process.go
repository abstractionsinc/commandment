package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

type processAdapterError struct {
	operation string
	subject   string
	cause     error
}

func (err *processAdapterError) Error() string {
	text := "cli: " + err.operation
	if err.subject != "" {
		text += " " + err.subject
	}
	if err.cause != nil {
		text += ": " + err.cause.Error()
	}
	return text
}

func (err *processAdapterError) Unwrap() error { return err.cause }

// runApplicationFromProcess captures current-process inputs once and enters
// the same private Run engine used by Application.Run.
// Process capture is adapter work only; it does not pre-analyze or pre-expand
// command input.
func runApplicationFromProcess(ctx context.Context, app Application) error {
	model := app.mustStaticProgram()
	activationName := shellCompletionActivationName(model.Application().name)
	if activationValue, present := os.LookupEnv(activationName); present {
		return serveCompletionProcessWithNativeLoader(ctx, app, activationName, activationValue, append([]string(nil), os.Args[1:]...), os.Stdin, os.Stdout, captureProcessHost, processResponseFileLoadBounded)
	}
	environment, workingDirectory, responseFiles, err := captureProcessHost()
	if err != nil {
		return err
	}
	availableSignals := app.signalCatalog().available(true)
	request := RunRequest{
		Args:             os.Args[1:],
		Env:              environment,
		WorkingDirectory: workingDirectory,
		ResponseFiles:    responseFiles,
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
	environment, err := EnvFromEnviron(os.Environ())
	if err != nil {
		failure := &processAdapterError{
			operation: "capture process environment",
			cause:     err,
		}
		return nil, "", ResponseFileAccess{}, failure
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		failure := &processAdapterError{
			operation: "capture process working directory",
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
		failure := &processAdapterError{
			operation: "check response-file context",
			cause:     context.Cause(ctx),
		}
		return ResponseFile{}, failure
	}
	path := request.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(request.Base, path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		result := &processAdapterError{
			operation: "resolve response file",
			subject:   strconv.Quote(request.Path),
			cause:     err,
		}
		return ResponseFile{}, result
	}
	// #nosec G304 -- response-file path is the requested host source, resolved above.
	file, err := os.Open(path)
	if err != nil {
		result := &processAdapterError{
			operation: "read response file",
			subject:   strconv.Quote(path),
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
		result := &processAdapterError{
			operation: "read response file",
			subject:   strconv.Quote(path),
			cause:     err,
		}
		return ResponseFile{}, result
	}
	if ctx.Err() != nil {
		failure := &processAdapterError{
			operation: "check response-file context",
			cause:     context.Cause(ctx),
		}
		return ResponseFile{}, failure
	}
	responseFile := ResponseFile{
		Key:         path,
		Location:    path,
		IncludeBase: filepath.Dir(path),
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
	content, err := io.ReadAll(io.LimitReader(reader, int64(limit)))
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
